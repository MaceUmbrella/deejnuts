package deej

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/omriharel/deej/pkg/deej/util"
)

// processes that are never added to a slider: deej itself and the Windows shell and system parts
var addFocusedSkip = map[string]bool{
	"deej.exe": true, "deej-debug.exe": true, "deej-release.exe": true, "deej nuts.exe": true,
	"explorer.exe": true, "applicationframehost.exe": true, "searchhost.exe": true, "searchapp.exe": true,
	"shellexperiencehost.exe": true, "startmenuexperiencehost.exe": true, "lockapp.exe": true,
	"textinputhost.exe": true, "systemsettings.exe": true, "dwm.exe": true, "csrss.exe": true,
	"winlogon.exe": true, "taskmgr.exe": true, "logonui.exe": true, "system": true, "idle": true,
	"widgets.exe": true, "sihost.exe": true, "fontdrvhost.exe": true, "consent.exe": true,
}

// foregroundExe picks the app to add from the process names of the window in front (lower case).
// It returns "" when there is no app that can be added
func foregroundExe(names []string) string {
	self := ""
	if p, err := os.Executable(); err == nil {
		self = strings.ToLower(filepath.Base(p))
	}
	for _, n := range names {
		n = strings.ToLower(strings.TrimSpace(n))
		if n == "" || n == self || addFocusedSkip[n] || !strings.HasSuffix(n, ".exe") {
			continue
		}
		return n
	}
	return ""
}

// addTargetToSlider adds an app to one slider. It returns the new slider list (the input is not
// changed) and false when the app is already on that slider
func addTargetToSlider(sliders [][]string, idx int, exe string) ([][]string, bool, error) {
	exe = strings.ToLower(strings.TrimSpace(exe))
	if exe == "" {
		return sliders, false, fmt.Errorf("No app to add.")
	}
	if idx < 0 || idx >= len(sliders) {
		return sliders, false, fmt.Errorf("The slider for new apps does not exist. Select a slider on the Keyboard page.")
	}
	for _, t := range sliders[idx] {
		if strings.EqualFold(strings.TrimSpace(t), exe) {
			return sliders, false, nil
		}
		if strings.EqualFold(strings.TrimSpace(t), modeSliderTarget) {
			return sliders, false, fmt.Errorf("That slider changes the mode. Select a different slider on the Keyboard page.")
		}
	}
	out := make([][]string, len(sliders))
	for i := range sliders {
		out[i] = append([]string{}, sliders[i]...)
	}
	out[idx] = append(out[idx], exe)
	return out, true, nil
}

// sliderDisplayName is the name of a slider as the settings window shows it
func sliderDisplayName(ec EditableConfig, idx int) string {
	if opt, ok := ec.SliderOptions[strconv.Itoa(idx)]; ok {
		if name := cleanSliderName(opt.Name); name != "" {
			return name
		}
	}
	return fmt.Sprintf("Slider %d", idx+1)
}

// the last app in front that can be added. The tray menu takes the focus, so the menu row uses this
var lastForeground struct {
	sync.Mutex
	exe string
}

func rememberForeground(exe string) {
	if exe == "" {
		return
	}
	lastForeground.Lock()
	lastForeground.exe = exe
	lastForeground.Unlock()
}

func lastForegroundExe() string {
	lastForeground.Lock()
	defer lastForeground.Unlock()
	return lastForeground.exe
}

// trackForeground remembers the app in front, until deej quits (Windows only)
func (d *Deej) trackForeground() {
	if runtime.GOOS != "windows" {
		return
	}
	go func() {
		defer recoverCrash()
		// look up the process only when the window in front changes: a process lookup is a full process
		// snapshot, and doing it every second cost idle CPU for a feature that is rarely used
		// a window must stay in front for one full tick before the lookup: the lookup keeps a 350 ms cache
		// (shared with the "current app" slider), so a lookup right after a change could get the old app
		var lastWindow, pending uintptr
		for {
			if w := util.ForegroundWindowID(); w != 0 && w != lastWindow {
				if w != pending {
					pending = w
					time.Sleep(time.Second)
					continue
				}
				lastWindow = w
				if names, err := util.GetCurrentWindowProcessNames(); err == nil {
					rememberForeground(foregroundExe(names))
				}
			}
			time.Sleep(time.Second)
		}
	}()
}

// AddAppToSlider adds an app to the slider of the "add app" shortcut, through the normal save,
// and says what happened
func (d *Deej) AddAppToSlider(exe string) error {
	if exe == "" {
		d.notifier.Notify("No app to add", "Put the app in front, then try again.")
		return fmt.Errorf("No app is in front.")
	}
	ec := d.config.Editable()
	idx := ec.Hotkeys.AddFocusedSlider
	name := sliderDisplayName(ec, idx)
	sliders, added, err := addTargetToSlider(ec.Sliders, idx, exe)
	if err != nil {
		d.notifier.Notify("Could not add "+exe, err.Error())
		return err
	}
	if !added {
		d.notifier.Notify(exe+" is on the slider", exe+" is already on "+name+".")
		return nil
	}
	ec.Sliders = sliders
	if err := d.config.Save(ec); err != nil {
		d.logger.Warnw("Could not save the added app", "error", err)
		d.notifier.Notify("Could not add "+exe, "deej nuts did not save the change.")
		return err
	}
	d.logger.Infow("Added the app in front to a slider", "app", exe, "slider", idx)
	d.notifier.Notify("Added "+exe+" to "+name, "The slider now controls this app.")
	return nil
}

// AddForegroundApp is the shortcut action: the app in front now
func (d *Deej) AddForegroundApp() error {
	names, err := util.GetCurrentWindowProcessNames()
	if err != nil {
		return fmt.Errorf("This system cannot find the app in front.")
	}
	return d.AddAppToSlider(foregroundExe(names))
}

// AddLastForegroundApp is the tray row action: the app that was in front before the menu opened
func (d *Deej) AddLastForegroundApp() error {
	return d.AddAppToSlider(lastForegroundExe())
}
