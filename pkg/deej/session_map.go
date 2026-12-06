package deej

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/omriharel/deej/pkg/deej/util"
	"github.com/thoas/go-funk"
	"go.uber.org/zap"
)

type sessionMap struct {
	deej   *Deej
	logger *zap.SugaredLogger

	m    map[string][]Session
	lock sync.Locker

	// refreshes now come from the tray, slider moves, the settings window and the auto-refresh timer
	refreshLock sync.Mutex

	// category of each app session by key (games, music...), guarded by lock
	categories map[string]string

	// apps we already told the user about joining a category slider, so each is announced once
	announced     map[string]bool
	firstScanDone bool

	// the user's add/ignore answers for category apps
	choices *appChoices

	// volume ramps in progress, by session. a newer volume change cancels a ramp
	rampLock sync.Mutex
	rampGen  map[Session]int

	// sliders that wait for a hand on them before they make an app louder (ramp_pickup),
	// and when the last connect notification was shown. guarded by rampLock
	pickupLocked   map[int]bool
	lastRampNotice time.Time

	// session keys seen in the previous scan, to spot newly opened apps
	knownKeys map[string]bool

	sessionFinder SessionFinder

	lastSessionRefresh time.Time
	unmappedSessions   []Session
}

const (
	masterSessionName = "master" // master device volume
	systemSessionName = "system" // system sounds volume
	inputSessionName  = "mic"    // microphone input level

	// some targets need to be transformed before their correct audio sessions can be accessed.
	// this prefix identifies those targets to ensure they don't contradict with another similarly-named process
	specialTargetTransformPrefix = "deej."

	// targets the currently active window (Windows-only, experimental)
	specialTargetCurrentWindow = "current"

	// targets all currently unmapped sessions (experimental)
	specialTargetAllUnmapped = "unmapped"

	// this threshold constant assumes that re-acquiring all sessions is a kind of expensive operation,
	// and needs to be limited in some manner. this value was previously user-configurable through a config
	// key "process_refresh_frequency", but exposing this type of implementation detail seems wrong now
	minTimeBetweenSessionRefreshes = time.Second * 5

	// determines whether the map should be refreshed when a slider moves.
	// this is a bit greedy but allows us to ensure sessions are always re-acquired, which is
	// especially important for process groups (because you can have one ongoing session
	// always preventing lookup of other processes bound to its slider, which forces the user
	// to manually refresh sessions). a cleaner way to do this down the line is by registering to notifications
	// whenever a new session is added, but that's too hard to justify for how easy this solution is
	maxTimeBetweenSessionRefreshes = time.Second * 45
)

// this matches friendly device names (on Windows), e.g. "Headphones (Realtek Audio)"
var deviceSessionKeyPattern = regexp.MustCompile(`^.+ \(.+\)$`)

func newSessionMap(deej *Deej, logger *zap.SugaredLogger, sessionFinder SessionFinder) (*sessionMap, error) {
	logger = logger.Named("sessions")

	m := &sessionMap{
		deej:          deej,
		logger:        logger,
		m:             make(map[string][]Session),
		lock:          &sync.Mutex{},
		categories:    map[string]string{},
		announced:     map[string]bool{},
		choices:       loadAppChoices(),
		rampGen:       map[Session]int{},
		pickupLocked:  map[int]bool{},
		knownKeys:     map[string]bool{},
		sessionFinder: sessionFinder,
	}

	logger.Debug("Created session map instance")

	return m, nil
}

func (m *sessionMap) initialize() error {
	if err := m.getAndAddSessions(); err != nil {
		m.logger.Warnw("Failed to get all sessions during session map initialization", "error", err)
		return fmt.Errorf("get all sessions during init: %w", err)
	}

	m.setupOnConfigReload()
	m.setupOnSliderMove()

	return nil
}

func (m *sessionMap) release() error {
	if err := m.sessionFinder.Release(); err != nil {
		m.logger.Warnw("Failed to release session finder during session map release", "error", err)
		return fmt.Errorf("release session finder during release: %w", err)
	}

	return nil
}

// assumes the session map is clean!
// only call on a new session map or as part of refreshSessions which calls reset
func (m *sessionMap) getAndAddSessions() error {

	// mark that we're refreshing before anything else
	m.lastSessionRefresh = time.Now()
	m.unmappedSessions = nil

	sessions, err := m.sessionFinder.GetAllSessions()
	if err != nil {
		m.logger.Warnw("Failed to get sessions from session finder", "error", err)
		return fmt.Errorf("get sessions from SessionFinder: %w", err)
	}

	for _, session := range sessions {
		m.add(session)
		m.classifySession(session)

		if !m.sessionMapped(session) {
			m.logger.Debugw("Tracking unmapped session", "session", session)
			m.unmappedSessions = append(m.unmappedSessions, session)
		}
	}

	m.logger.Infow("Got all audio sessions successfully", "sessionMap", m)

	m.announceCategoryMatches()

	// newly opened apps start at whatever volume they had last time. bring them to where their
	// slider physically is (match_new_apps_to_slider)
	current := map[string]bool{}
	newKeys := map[string]bool{}
	for _, session := range sessions {
		key := session.Key()
		current[key] = true
		if !m.knownKeys[key] {
			newKeys[key] = true
		}
	}
	m.knownKeys = current

	if len(newKeys) > 0 && m.deej.config.Automations.MatchNewApps {
		go m.matchSessionsToSliders(newKeys)
	}

	return nil
}

func (m *sessionMap) setupOnConfigReload() {
	configReloadedChannel := m.deej.config.SubscribeToChanges()

	go func() {
		for {
			select {
			case <-configReloadedChannel:
				m.logger.Info("Detected config reload, attempting to re-acquire all audio sessions")
				m.refreshSessions(false)
			}
		}
	}()
}

func (m *sessionMap) setupOnSliderMove() {
	sliderEventsChannel := m.deej.serial.SubscribeToSliderMoveEvents()

	go func() {
		for {
			select {
			case event := <-sliderEventsChannel:
				m.handleSliderMoveEvent(event)
			}
		}
	}()
}

// performance: explain why force == true at every such use to avoid unintended forced refresh spams
func (m *sessionMap) refreshSessions(force bool) {
	m.refreshLock.Lock()
	defer m.refreshLock.Unlock()

	// make sure enough time passed since the last refresh, unless force is true in which case always clear
	if !force && m.lastSessionRefresh.Add(minTimeBetweenSessionRefreshes).After(time.Now()) {
		return
	}

	// clear and release sessions first
	m.clear()

	if err := m.getAndAddSessions(); err != nil {
		m.logger.Warnw("Failed to re-acquire all audio sessions", "error", err)
	} else {
		m.logger.Debug("Re-acquired sessions successfully")
	}
}

// returns true if a session is not currently mapped to any slider, false otherwise
// special sessions (master, system, mic) and device-specific sessions always count as mapped,
// even when absent from the config. this makes sense for every current feature that uses "unmapped sessions"
func (m *sessionMap) sessionMapped(session Session) bool {

	// count master/system/mic as mapped
	if funk.ContainsString([]string{masterSessionName, systemSessionName, inputSessionName}, session.Key()) {
		return true
	}

	// count device sessions as mapped
	if deviceSessionKeyPattern.MatchString(session.Key()) {
		return true
	}

	matchFound := false
	category := m.categoryOf(session.Key())

	// look through the actual mappings
	m.deej.config.SliderMapping.iterate(func(sliderIdx int, targets []string) {
		for _, target := range targets {

			// a slider following this session's category counts as a mapping
			if category != "" && strings.EqualFold(target, specialTargetTransformPrefix+category) {
				matchFound = true
				return
			}

			// ignore special transforms
			if m.targetHasSpecialTransform(target) {
				continue
			}

			// safe to assume this has a single element because we made sure there's no special transform
			target = m.resolveTarget(target)[0]

			if target == session.Key() {
				matchFound = true
				return
			}
		}
	})

	return matchFound
}

func (m *sessionMap) handleSliderMoveEvent(event SliderMoveEvent) {
	if m.deej.Paused() {
		return
	}

	// first of all, ensure our session map isn't moldy
	if m.lastSessionRefresh.Add(maxTimeBetweenSessionRefreshes).Before(time.Now()) {
		m.logger.Debug("Stale session map detected on slider move, refreshing")
		m.refreshSessions(true)
	}

	// get the targets mapped to this slider from the config
	targets, ok := m.deej.config.SliderMapping.get(event.SliderID)

	// if slider not found in config, silently ignore
	if !ok {
		return
	}

	targetFound := false
	adjustmentFailed := false

	// for each possible target for this slider...
	for _, target := range targets {

		// resolve the target name by cleaning it up and applying any special transformations.
		// depending on the transformation applied, this can result in more than one target name
		resolvedTargets := m.resolveTarget(target)

		// for each resolved target...
		for _, resolvedTarget := range resolvedTargets {

			// check the map for matching sessions
			sessions, ok := m.get(resolvedTarget)

			// no sessions matching this target - move on
			if !ok {
				continue
			}

			targetFound = true

			// iterate all matching sessions and adjust the volume of each one
			settling := m.deej.serial.Settling()
			for _, session := range sessions {
				smooth, apply := m.rampDecision(event.SliderID, session, event.PercentValue, settling)
				if !apply {
					continue
				}
				if err := m.setVolume(session, event.PercentValue, smooth); err != nil {
					m.logger.Warnw("Failed to set target session volume", "error", err)
					adjustmentFailed = true
				}
			}
		}
	}

	// if we still haven't found a target or the volume adjustment failed, maybe look for the target again.
	// processes could've opened since the last time this slider moved.
	// if they haven't, the cooldown will take care to not spam it up
	if !targetFound {
		m.refreshSessions(false)
	} else if adjustmentFailed {

		// performance: the reason that forcing a refresh here is okay is that we'll only get here
		// when a session's SetVolume call errored, such as in the case of a stale master session
		// (or another, more catastrophic failure happens)
		m.refreshSessions(true)
	}
}

func (m *sessionMap) targetHasSpecialTransform(target string) bool {
	return strings.HasPrefix(target, specialTargetTransformPrefix)
}

func (m *sessionMap) resolveTarget(target string) []string {

	// start by ignoring the case
	target = strings.ToLower(target)

	// look for any special targets first, by examining the prefix
	if m.targetHasSpecialTransform(target) {
		return m.applyTargetTransform(strings.TrimPrefix(target, specialTargetTransformPrefix))
	}

	return []string{target}
}

func (m *sessionMap) applyTargetTransform(specialTargetName string) []string {

	// select the transformation based on its name
	switch specialTargetName {

	// get current active window
	case specialTargetCurrentWindow:
		currentWindowProcessNames, err := util.GetCurrentWindowProcessNames()

		// silently ignore errors here, as this is on deej's "hot path" (and it could just mean the user's running linux)
		if err != nil {
			return nil
		}

		// we could have gotten a non-lowercase names from that, so let's ensure we return ones that are lowercase
		for targetIdx, target := range currentWindowProcessNames {
			currentWindowProcessNames[targetIdx] = strings.ToLower(target)
		}

		// remove dupes
		return funk.UniqString(currentWindowProcessNames)

	// every running app of a category (deej.games, deej.music...) that isn't on a slider by name
	case categoryGames, categoryMusic, categoryVoice, categoryBrowsers:
		return m.sessionsInCategory(specialTargetName)

	// get currently unmapped sessions
	case specialTargetAllUnmapped:
		targetKeys := make([]string, len(m.unmappedSessions))
		for sessionIdx, session := range m.unmappedSessions {
			targetKeys[sessionIdx] = session.Key()
		}

		return targetKeys
	}

	return nil
}

func (m *sessionMap) add(value Session) {
	m.lock.Lock()
	defer m.lock.Unlock()

	key := value.Key()

	existing, ok := m.m[key]
	if !ok {
		m.m[key] = []Session{value}
	} else {
		m.m[key] = append(existing, value)
	}
}

func (m *sessionMap) get(key string) ([]Session, bool) {
	m.lock.Lock()
	defer m.lock.Unlock()

	value, ok := m.m[key]
	return value, ok
}

func (m *sessionMap) clear() {
	// forget ramp bookkeeping for sessions that are about to be released
	m.rampLock.Lock()
	m.rampGen = map[Session]int{}
	m.rampLock.Unlock()

	m.lock.Lock()
	defer m.lock.Unlock()

	m.logger.Debug("Releasing and clearing all audio sessions")

	for key, sessions := range m.m {
		for _, session := range sessions {
			session.Release()
		}

		delete(m.m, key)
	}

	m.logger.Debug("Session map cleared")
}

func (m *sessionMap) String() string {
	m.lock.Lock()
	defer m.lock.Unlock()

	sessionCount := 0

	for _, value := range m.m {
		sessionCount += len(value)
	}

	return fmt.Sprintf("<%d audio sessions>", sessionCount)
}

// audioTargets lists the names of apps and devices that currently have audio sessions,
// for the settings window's pickers. master, system and mic are left out
func (m *sessionMap) audioTargets() (apps []string, devices []string) {
	m.lock.Lock()
	defer m.lock.Unlock()

	apps = []string{}
	devices = []string{}

	for key := range m.m {
		switch {
		case key == masterSessionName || key == systemSessionName || key == inputSessionName:
		case strings.HasSuffix(key, ".exe"):
			apps = append(apps, key)
		case strings.Contains(key, "("):
			// windows device sessions use the device's friendly name, e.g. "speakers (realtek audio)"
			devices = append(devices, key)
		default:
			apps = append(apps, key)
		}
	}

	sort.Strings(apps)
	sort.Strings(devices)

	return apps, devices
}

// startAutoRefresh re-scans audio sessions on the interval set in the config (0 = off)
func (m *sessionMap) startAutoRefresh() {
	go func() {
		for {
			interval := m.effectiveRefreshInterval()
			if interval <= 0 {
				time.Sleep(5 * time.Second)
				continue
			}

			time.Sleep(time.Duration(interval) * time.Second)

			if m.effectiveRefreshInterval() > 0 {
				m.logger.Debug("Auto-refreshing audio sessions")
				m.refreshSessions(false)
			}
		}
	}()
}

func (m *sessionMap) classifySession(session Session) {
	key := session.Key()
	if key == masterSessionName || key == systemSessionName || key == inputSessionName ||
		deviceSessionKeyPattern.MatchString(key) {
		return
	}

	m.lock.Lock()
	_, known := m.categories[key]
	m.lock.Unlock()
	if known {
		return
	}

	path := ""
	if pather, ok := session.(processPather); ok {
		path = pather.ProcessPath()
	}

	category := classifyApp(key, path)

	m.lock.Lock()
	m.categories[key] = category
	m.lock.Unlock()

	if category != "" {
		m.logger.Debugw("Classified app", "app", key, "category", category, "path", path)
	}
}

func (m *sessionMap) categoryOf(key string) string {
	m.lock.Lock()
	defer m.lock.Unlock()
	return m.categories[key]
}

// explicitlyMappedTargets returns the lowercase names of apps that are put on a slider by name
func (m *sessionMap) explicitlyMappedTargets() map[string]bool {
	explicit := map[string]bool{}
	m.deej.config.SliderMapping.iterate(func(_ int, targets []string) {
		for _, t := range targets {
			if !m.targetHasSpecialTransform(t) {
				explicit[strings.ToLower(t)] = true
			}
		}
	})
	return explicit
}

// runningInCategory lists running apps of a category that could join its slider: not put on a
// slider by name (an explicit choice always wins) and not ignored by the user
func (m *sessionMap) runningInCategory(category string) []string {
	explicit := m.explicitlyMappedTargets()

	m.lock.Lock()
	keys := []string{}
	for key := range m.m {
		if m.categories[key] == category && !explicit[key] {
			keys = append(keys, key)
		}
	}
	m.lock.Unlock()

	result := []string{}
	for _, key := range keys {
		if !m.choices.isIgnored(key) {
			result = append(result, key)
		}
	}
	sort.Strings(result)

	return result
}

// sessionsInCategory lists the apps a category slider controls right now. with automation set to
// "auto" that's every running app of the category, otherwise only the ones the user added
func (m *sessionMap) sessionsInCategory(category string) []string {
	running := m.runningInCategory(category)
	if m.deej.config.Automations.mode(category) == automationAuto {
		return running
	}

	approved := []string{}
	for _, key := range running {
		if m.choices.isApproved(key) {
			approved = append(approved, key)
		}
	}
	return approved
}

// PendingApps lists running apps waiting for the user's ok, for categories set to "ask"
func (m *sessionMap) PendingApps() []PendingApp {
	pending := []PendingApp{}
	for category, idx := range m.categorySliders() {
		if m.deej.config.Automations.mode(category) != automationAsk {
			continue
		}
		for _, key := range m.runningInCategory(category) {
			if !m.choices.isApproved(key) {
				pending = append(pending, PendingApp{App: key, Category: category, Slider: idx})
			}
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i].App < pending[j].App })
	return pending
}

// CategoryMatches returns, for each category, the running apps it currently controls
func (m *sessionMap) CategoryMatches() map[string][]string {
	result := map[string][]string{}
	for _, c := range allCategories {
		result[c.ID] = m.sessionsInCategory(c.ID)
	}
	return result
}

// categorySliders maps each category that's on a slider to that slider's index
func (m *sessionMap) categorySliders() map[string]int {
	result := map[string]int{}
	m.deej.config.SliderMapping.iterate(func(idx int, targets []string) {
		for _, t := range targets {
			name := strings.TrimPrefix(strings.ToLower(t), specialTargetTransformPrefix)
			if m.targetHasSpecialTransform(strings.ToLower(t)) && isCategory(name) {
				if existing, ok := result[name]; !ok || idx < existing {
					result[name] = idx
				}
			}
		}
	})
	return result
}

// announceCategoryMatches tells the user about apps that just started: ones that joined a slider
// on their own (automation "auto"), and ones waiting for a yes (automation "ask").
// apps already running when deej starts are announced quietly, i.e. not at all
func (m *sessionMap) announceCategoryMatches() {
	automations := m.deej.config.Automations

	joined := []string{}
	joinedSlider, joinedCategory := -1, ""
	asking := []PendingApp{}

	for category, idx := range m.categorySliders() {
		mode := automations.mode(category)

		for _, key := range m.runningInCategory(category) {
			if m.announced[key] {
				continue
			}
			m.announced[key] = true

			if !m.firstScanDone {
				continue
			}

			switch {
			case mode == automationAuto:
				joined = append(joined, key)
				if joinedSlider < 0 {
					joinedSlider, joinedCategory = idx, category
				}
			case mode == automationAsk && !m.choices.isApproved(key):
				asking = append(asking, PendingApp{App: key, Category: category, Slider: idx})
			}
		}
	}

	m.firstScanDone = true

	if len(joined) > 0 {
		m.logger.Infow("New apps joined category sliders", "apps", joined)

		if automations.NotifyNewApps {
			info := categoryInfo(joinedCategory)
			if len(joined) == 1 {
				m.deej.notifier.Notify(fmt.Sprintf("%s is on Slider %d", joined[0], joinedSlider+1),
					fmt.Sprintf("deej found a new %s and added it to Slider %d (%s).", info.One, joinedSlider+1, info.Label))
			} else {
				m.deej.notifier.Notify(fmt.Sprintf("deej nuts added %d new apps to your sliders", len(joined)), strings.Join(joined, ", "))
			}
		}
	}

	if len(asking) > 0 {
		m.logger.Infow("New apps waiting for the user's ok", "apps", asking)

		first := asking[0]
		info := categoryInfo(first.Category)
		title := fmt.Sprintf("deej found a new %s: %s", info.One, first.App)
		if len(asking) > 1 {
			title = fmt.Sprintf("deej found %d new apps", len(asking))
		}

		// toasts can't carry buttons here, so the answer happens in the tray menu or settings window
		m.deej.notifier.Notify(title,
			fmt.Sprintf("Add it to Slider %d (%s)? Right-click the deej tray icon and select \"Review new apps\".", first.Slider+1, info.Label))
	}
}

// usesCategories reports whether any slider follows a category
func (m *sessionMap) usesCategories() bool {
	return len(m.categorySliders()) > 0
}

// sliders that follow a category need new apps picked up without a slider move,
// so they get a 10 second refresh even when auto refresh is off
func (m *sessionMap) effectiveRefreshInterval() int {
	interval := m.deej.config.SessionRefreshInterval
	if interval <= 0 && m.usesCategories() {
		return 10
	}
	return interval
}

// setVolume sets a session's volume. with smooth on, an increase is ramped over ramp_seconds
// instead of jumping, which protects ears when a reconnecting board reports a slider at 100%
func (m *sessionMap) setVolume(session Session, target float32, smooth bool) error {
	m.rampLock.Lock()
	m.rampGen[session]++
	gen := m.rampGen[session]
	m.rampLock.Unlock()

	current := session.GetVolume()
	if current == target {
		return nil
	}


	if !smooth || target-current < rampThreshold {
		return session.SetVolume(target)
	}

	m.logger.Debugw("Ramping volume up gently", "session", session.Key(), "from", current, "to", target)

	go func() {
		const stepDelay = 100 * time.Millisecond
		steps := int(clampRampSeconds(m.deej.config.Automations.RampSeconds) * 10)

		for i := 1; i <= steps; i++ {
			time.Sleep(stepDelay)

			m.rampLock.Lock()
			cancelled := m.rampGen[session] != gen
			m.rampLock.Unlock()
			if cancelled {
				return
			}

			v := current + (target-current)*float32(i)/float32(steps)
			if err := session.SetVolume(v); err != nil {
				return
			}
		}
	}()

	return nil
}

// matchSessionsToSliders sets the given (newly opened) sessions to their slider's current position
func (m *sessionMap) matchSessionsToSliders(keys map[string]bool) {
	values := m.deej.serial.CurrentValues()
	if values == nil {
		return
	}

	for sliderIdx, value := range values {
		targets, ok := m.deej.config.SliderMapping.get(sliderIdx)
		if !ok {
			continue
		}

		for _, target := range targets {
			for _, resolved := range m.resolveTarget(target) {
				if !keys[resolved] {
					continue
				}

				sessions, ok := m.get(resolved)
				if !ok {
					continue
				}

				for _, session := range sessions {
					m.logger.Debugw("Matching new app to its slider", "session", resolved, "slider", sliderIdx, "volume", value)
					if err := m.setVolume(session, value, false); err != nil {
						m.logger.Debugw("Failed to match app volume", "error", err)
					}
				}
			}
		}
	}
}

// a volume increase smaller than this is not ramped and does not wait for a hand on the slider
const rampThreshold = 0.1

// rampDecision says how a slider event changes one session right after the board (re)connects.
// apply false: keep the session as it is (ramp_pickup: the slider would make it louder and
// was not moved yet). once the slider moves after the settle time, it takes over, ramped
func (m *sessionMap) rampDecision(slider int, session Session, target float32, settling bool) (smooth bool, apply bool) {
	auto := m.deej.config.Automations

	m.rampLock.Lock()
	locked := m.pickupLocked[slider]
	m.rampLock.Unlock()

	if !auto.SmoothVolume || !auto.RampPickup {
		if locked {
			m.setPickupLocked(slider, false)
		}
		louder := settling && target-session.GetVolume() >= rampThreshold
		if louder {
			m.rampNotice(auto.SmoothVolume, false)
		}
		return auto.SmoothVolume && settling, true
	}

	if settling {
		if target-session.GetVolume() >= rampThreshold {
			m.setPickupLocked(slider, true)
			m.rampNotice(true, true)
			return false, false
		}
		return true, !locked
	}

	if locked {
		// the first move after the settle time is the hand on the slider: unlock, ramp to it
		m.setPickupLocked(slider, false)
		m.logger.Debugw("Slider moved, louder volume unlocked", "slider", slider)
		return true, true
	}
	return false, true
}

func (m *sessionMap) setPickupLocked(slider int, locked bool) {
	m.rampLock.Lock()
	defer m.rampLock.Unlock()
	if locked {
		m.pickupLocked[slider] = true
	} else {
		delete(m.pickupLocked, slider)
	}
}

// rampNotice tells the user, once per connect, that the board makes apps louder
func (m *sessionMap) rampNotice(smooth bool, pickup bool) {
	m.rampLock.Lock()
	if time.Since(m.lastRampNotice) < 10*time.Second {
		m.rampLock.Unlock()
		return
	}
	m.lastRampNotice = time.Now()
	m.rampLock.Unlock()

	seconds := strconv.FormatFloat(clampRampSeconds(m.deej.config.Automations.RampSeconds), 'f', -1, 64)
	switch {
	case pickup:
		m.deej.notifier.Notify("Move a slider to make it louder",
			"Some apps are quieter than their slider. Move the slider to set the volume.")
	case smooth:
		m.deej.notifier.Notify("Volume goes up slowly",
			"The board makes some apps louder. The volume moves to the slider positions in "+seconds+" s.")
	default:
		m.deej.notifier.Notify("Volume changed fast",
			"The board made some apps louder at once. To protect your ears, turn on smooth volume in Automations.")
	}
}
