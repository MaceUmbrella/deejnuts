//go:build windows
// +build windows

package systray

import (
	"crypto/md5"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/getlantern/appdir"
	"github.com/getlantern/uuid"
	"github.com/lxn/walk"
	"github.com/lxn/win"
)

var (
	tmpDir     string
	mainWindow *walk.MainWindow
	webView    *walk.WebView
	notifyIcon *walk.NotifyIcon

	actions = make(map[int32]*walk.Action)
	menus   = make(map[int32]*walk.Menu)

	okayToClose int32

	// deej: what the notify icon shows now, to put it back after explorer restarts
	trayLock       sync.Mutex
	iconHandles    = make(map[string]win.HICON)
	lastIconHandle win.HICON
	lastTooltip    string

	taskbarCreatedMsg uint32
	oldWndProc        uintptr
	onResume          func()
	onDeviceChange    func()
)

const (
	wmPowerBroadcast      = 0x0218
	pbtAPMResumeSuspend   = 0x0007
	pbtAPMResumeAutomatic = 0x0012
	wmDeviceChange        = 0x0219
	dbtDevNodesChanged    = 0x0007
	wmNotifyIconCallback  = win.WM_APP // same message id that walk uses for its notify icon
)

// wndProc watches the hidden main window (deej addition). it re-adds the tray icon when explorer
// restarts and reports when the PC wakes up. everything else goes to walk
func wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch {
	case taskbarCreatedMsg != 0 && uint32(msg) == taskbarCreatedMsg:
		readdNotifyIcon(win.HWND(hwnd))
	case msg == wmPowerBroadcast && (wParam == pbtAPMResumeAutomatic || wParam == pbtAPMResumeSuspend):
		if f := onResume; f != nil {
			f()
		}
	case msg == wmDeviceChange && wParam == dbtDevNodesChanged:
		if f := onDeviceChange; f != nil {
			f()
		}
	}
	return win.CallWindowProc(oldWndProc, win.HWND(hwnd), uint32(msg), wParam, lParam)
}

// readdNotifyIcon adds the tray icon again with the last icon and tooltip (NIM_ADD)
func readdNotifyIcon(hwnd win.HWND) {
	trayLock.Lock()
	icon, tip := lastIconHandle, lastTooltip
	trayLock.Unlock()
	if icon == 0 {
		return // no icon was set yet
	}

	nid := win.NOTIFYICONDATA{
		HWnd:             hwnd,
		UFlags:           win.NIF_MESSAGE | win.NIF_ICON | win.NIF_TIP,
		UCallbackMessage: wmNotifyIconCallback,
		HIcon:            icon,
	}
	nid.CbSize = uint32(unsafe.Sizeof(nid) - unsafe.Sizeof(win.HICON(0)))
	copy(nid.SzTip[:127], syscall.StringToUTF16(tip))

	if win.Shell_NotifyIcon(win.NIM_ADD, &nid) {
		nid.UVersion = win.NOTIFYICON_VERSION
		win.Shell_NotifyIcon(win.NIM_SETVERSION, &nid)
	}
}

// SetOnResume sets a function to run when the PC wakes up from sleep (deej addition). Windows can
// send it more than once for one wake-up
func SetOnResume(f func()) {
	onResume = f
}

// SetOnDeviceChange sets a function to run when a device is added or removed (deej addition). Windows
// sends DBT_DEVNODESCHANGED to every top-level window, so no registration is needed. f runs on the
// window thread: it must return fast
func SetOnDeviceChange(f func()) {
	onDeviceChange = f
}

func nativeLoop(title string, width int, height int) {
	if randomPath, uuidErr := uuid.NewRandom(); uuidErr != nil {
		fail("Unable to generate guid for creating temp dir (this should never happen): %v", uuidErr)
	} else {
		tmpDir := filepath.Join(appdir.General("systray"), randomPath.String())
		if dirErr := os.MkdirAll(tmpDir, 0755); dirErr != nil {
			fail("Error creating temp dir: %s", dirErr)
		} else {
			walk.Resources.SetRootDirPath(tmpDir)
			defer os.RemoveAll(tmpDir)
		}
	}

	var err error
	mainWindow, err = walk.NewMainWindow()
	if err != nil {
		fail("Unable to create main window", err)
	}
	taskbarCreatedMsg = win.RegisterWindowMessage(syscall.StringToUTF16Ptr("TaskbarCreated"))
	oldWndProc = win.SetWindowLongPtr(mainWindow.Handle(), win.GWLP_WNDPROC, syscall.NewCallback(wndProc))
	mainWindow.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		// don't close app unless we're actually finished
		actuallyClose := atomic.LoadInt32(&okayToClose) == 1
		*canceled = !actuallyClose
		if !actuallyClose {
			mainWindow.SetVisible(false)
		}
	})
	layout := walk.NewVBoxLayout()
	if err := mainWindow.SetLayout(layout); err != nil {
		fail("Unable to set main layout", err)
	}
	notifyIcon, err = walk.NewNotifyIcon(mainWindow)
	if err != nil {
		fail("Unable to create notify icon", err)
	}

	// deej: left click opens the quick settings popup (right click still shows the menu)
	notifyIcon.MouseUp().Attach(func(x, y int, button walk.MouseButton) {
		if button == walk.LeftButton && onLeftClick != nil {
			go onLeftClick()
		}
		// with no menu items, walk shows no native menu: the app draws its own
		if button == walk.RightButton && onRightClick != nil {
			go onRightClick()
		}
	})
	if title != "" {
		webView, err = walk.NewWebView(mainWindow)
		if err != nil {
			fail("Unable to create web view", err)
		}
		if err := mainWindow.SetTitle(title); err != nil {
			fail("Unable to set main title", err)
		}
		if err := mainWindow.SetWidth(width); err != nil {
			fail("Unable to set width", err)
		}
		if err := mainWindow.SetHeight(height); err != nil {
			fail("Unable to set height", err)
		}
	}
	systrayReady()
	mainWindow.Run()
}

func quit() {
	atomic.StoreInt32(&okayToClose, 1)
	mainWindow.Close()
	notifyIcon.Dispose()
	systrayExit()
}

// SetIcon sets the systray icon.
// iconBytes should be the content of .ico for windows and .ico/.jpg/.png
// for other platforms.
func SetIcon(iconBytes []byte) {
	md5 := md5.Sum(iconBytes)
	filename := fmt.Sprintf("%x.ico", md5)
	iconpath := filepath.Join(walk.Resources.RootDirPath(), filename)
	// First, try to find a previously loaded icon in walk cache
	icon, err := walk.Resources.Icon(filename)
	if err != nil {
		// Cache miss, load the icon
		err := ioutil.WriteFile(iconpath, iconBytes, 0644)
		if err != nil {
			fail("Unable to save icon to disk", err)
		}
		defer os.Remove(iconpath)
		// deej: keep a handle of our own for re-adding the icon
		if h := win.HICON(win.LoadImage(0, syscall.StringToUTF16Ptr(iconpath), win.IMAGE_ICON, 0, 0, win.LR_LOADFROMFILE|win.LR_DEFAULTSIZE)); h != 0 {
			trayLock.Lock()
			iconHandles[filename] = h
			trayLock.Unlock()
		}
		icon, err = walk.Resources.Icon(filename)
		if err != nil {
			fail("Unable to load icon", err)
		}
	}
	trayLock.Lock()
	if h, ok := iconHandles[filename]; ok {
		lastIconHandle = h
	}
	trayLock.Unlock()
	if err = notifyIcon.SetIcon(icon); err != nil {
		retryTrayLater()
		return
	}
	if err = notifyIcon.SetVisible(true); err != nil {
		retryTrayLater()
	}
}

// SetTemplateIcon sets the systray icon as a template icon (on macOS), falling back
// to a regular icon on other platforms.
// templateIconBytes and iconBytes should be the content of .ico for windows and
// .ico/.jpg/.png for other platforms.
func SetTemplateIcon(templateIconBytes []byte, regularIconBytes []byte) {
	SetIcon(regularIconBytes)
}

// SetTitle sets the systray title, only available on Mac.
func SetTitle(title string) {
	// not supported on Windows
}

// SetTooltip sets the systray tooltip to display on mouse hover of the tray icon,
// only available on Mac and Windows.
func SetTooltip(tooltip string) {
	trayLock.Lock()
	lastTooltip = tooltip
	trayLock.Unlock()
	if err := notifyIcon.SetToolTip(tooltip); err != nil {
		retryTrayLater()
	}
}

// deej: Shell_NotifyIcon can fail for a short time (explorer is busy or restarts, the PC wakes up).
// that once stopped deej with a panic. now a failed icon or tooltip change sends the last icon and
// tooltip again a moment later. if explorer restarts, TaskbarCreated also adds the icon again
var trayRetryPending int32

const trayRetryDelay = 2 * time.Second

func retryTrayLater() {
	if !atomic.CompareAndSwapInt32(&trayRetryPending, 0, 1) {
		return // a retry is already waiting
	}
	time.AfterFunc(trayRetryDelay, func() {
		atomic.StoreInt32(&trayRetryPending, 0)
		if mainWindow != nil {
			refreshNotifyIcon(mainWindow.Handle())
		}
	})
}

// refreshNotifyIcon sends the last icon and tooltip again (NIM_MODIFY). if the icon is gone, it adds it
func refreshNotifyIcon(hwnd win.HWND) {
	trayLock.Lock()
	icon, tip := lastIconHandle, lastTooltip
	trayLock.Unlock()
	if icon == 0 {
		return // no icon was set yet
	}
	nid := win.NOTIFYICONDATA{
		HWnd:             hwnd,
		UFlags:           win.NIF_MESSAGE | win.NIF_ICON | win.NIF_TIP,
		UCallbackMessage: wmNotifyIconCallback,
		HIcon:            icon,
	}
	nid.CbSize = uint32(unsafe.Sizeof(nid) - unsafe.Sizeof(win.HICON(0)))
	copy(nid.SzTip[:127], syscall.StringToUTF16(tip))
	if !win.Shell_NotifyIcon(win.NIM_MODIFY, &nid) {
		readdNotifyIcon(hwnd)
	}
}

// ShowAppWindow shows the given URL in the application window. Only works if
// configureAppWindow has been called first.
func ShowAppWindow(url string) {
	if webView == nil {
		return
	}
	webView.SetURL(url)
	mainWindow.SetVisible(true)
}

func getOrCreateMenu(item *MenuItem) *walk.Menu {
	if item == nil {
		return notifyIcon.ContextMenu()
	}
	menu := menus[item.id]
	if menu != nil {
		return menu
	}
	menu, err := walk.NewMenu()
	if err != nil {
		fail("Unable to create new menu", err)
	}
	menus[item.id] = menu
	action := actions[item.id]
	// If we already have an action in array, it means an action is already created (as a simple action)
	// Get parent menu to remove it and create a menu entry instead
	if action != nil {
		parent := getOrCreateMenu(item.parent)
		parent.Actions().Remove(action)
		actions[item.id] = nil
		updateAction(item, getOrCreateAction(item, menu))
	}
	return menu
}

func getOrCreateAction(item *MenuItem, menu *walk.Menu) *walk.Action {
	action := actions[item.id]
	if action == nil {
		if menu != nil {
			action = walk.NewMenuAction(menu)
		} else {
			action = walk.NewAction()
		}
		action.Triggered().Attach(func() {
			select {
			case item.ClickedCh <- struct{}{}:
				// okay
			default:
				// no listener, ignore
			}
		})
		if err := getOrCreateMenu(item.parent).Actions().Add(action); err != nil {
			fail("Unable to add menu item to systray", err)
		}
		actions[item.id] = action
	}
	return action
}

func updateAction(item *MenuItem, action *walk.Action) {
	err := action.SetText(item.title)
	if err != nil {
		fail("Unable to set menu item text", err)
	}
	err = action.SetChecked(item.checked)
	if err != nil {
		fail("Unable to set menu item checked", err)
	}
	err = action.SetEnabled(!item.Disabled())
	if err != nil {
		fail("Unable to set menu item enabled", err)
	}
}

func addOrUpdateMenuItem(item *MenuItem) {
	updateAction(item, getOrCreateAction(item, nil))
}

// SetIcon sets the icon of a menu item. Only works on macOS and Windows.
// iconBytes should be the content of .ico/.jpg/.png
func (item *MenuItem) SetIcon(iconBytes []byte) {
	md5 := md5.Sum(iconBytes)
	filename := fmt.Sprintf("%x.ico", md5)
	iconpath := filepath.Join(walk.Resources.RootDirPath(), filename)
	// First, try to find a previously loaded icon in walk cache
	icon, err := walk.Resources.Image(filename)
	if err != nil {
		// Cache miss, load the icon
		err := ioutil.WriteFile(iconpath, iconBytes, 0644)
		if err != nil {
			fail("Unable to save icon to disk", err)
		}
		defer os.Remove(iconpath)
		icon, err = walk.Resources.Image(filename)
		if err != nil {
			fail("Unable to load icon", err)
		}
	}
	actions[item.id].SetImage(icon)
}

// SetTemplateIcon sets the icon of a menu item as a template icon (on macOS). On Windows, it
// falls back to the regular icon bytes and on Linux it does nothing.
// templateIconBytes and regularIconBytes should be the content of .ico for windows and
// .ico/.jpg/.png for other platforms.
func (item *MenuItem) SetTemplateIcon(templateIconBytes []byte, regularIconBytes []byte) {
	item.SetIcon(regularIconBytes)
}

func addSeparator(id int32) {
	action := walk.NewSeparatorAction()
	if err := notifyIcon.ContextMenu().Actions().Add(action); err != nil {
		fail("Unable to add separator", err)
	}
}

func hideMenuItem(item *MenuItem) {
	actions[item.id].SetVisible(false)
}

func showMenuItem(item *MenuItem) {
	actions[item.id].SetVisible(true)
}

func fail(msg string, err error) {
	panic(fmt.Errorf("%v: %v", msg, err))
}

var onLeftClick func()

var onRightClick func()

// SetOnRightClick sets a function to run when the tray icon is right-clicked (deej addition).
// add no menu items when you use it, or the native menu shows too
func SetOnRightClick(f func()) {
	onRightClick = f
}

// SetOnLeftClick sets a function to run when the tray icon is left-clicked (deej addition)
func SetOnLeftClick(f func()) {
	onLeftClick = f
}
