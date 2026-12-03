package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* ===== Проверка FPS: ищем реальные причины низкого FPS =====
   Не «магические твики», а то, что действительно отнимает кадры: память без XMP/EXPO,
   монитор в разъёме материнки, экран на 60 Гц, включённый VBS, экономия питания и т.д.
   Каждая проверка честно говорит, что не так, и либо чинит это кнопкой, либо объясняет как. */

type FpsCheck struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"` // ok | bad | warn | info
	Value  string `json:"value"`  // коротко: «4800 из 6000 МГц»
	Hint   string `json:"hint"`   // что это значит и что делать
	Fix    string `json:"fix"`    // действие: "tweak:<id>", "refresh", "laptoppower", "powerplan", "tab:<id>" или ""
	FixTxt string `json:"fixTxt"` // подпись кнопки
}

func apiFpsCheck() []FpsCheck {
	ensureTweaks()
	hw := readHw()
	laptop := hasBattery()
	res := []FpsCheck{}
	add := func(c FpsCheck) { res = append(res, c) }

	add(checkRam(hw, laptop))
	if c, ok := checkCable(hw, laptop); ok {
		add(c)
	}
	add(checkRefresh())
	add(checkVbs())
	add(checkPower(laptop))
	if c, ok := checkHags(hw); ok {
		add(c)
	}
	add(checkGameMode())
	if c, ok := checkDriverAge(hw); ok {
		add(c)
	}
	add(checkDisk())

	// сначала проблемы, потом предупреждения, потом всё хорошее
	rank := map[string]int{"bad": 0, "warn": 1, "info": 2, "ok": 3}
	for i := 1; i < len(res); i++ {
		for j := i; j > 0 && rank[res[j].Status] < rank[res[j-1].Status]; j-- {
			res[j], res[j-1] = res[j-1], res[j]
		}
	}
	bad := 0
	for _, c := range res {
		if c.Status == "bad" || c.Status == "warn" {
			bad++
		}
	}
	logLine("INFO", fmt.Sprintf("Проверка FPS: найдено проблем — %d", bad))
	return res
}

/* ---------- Сведения о железе одним вызовом PowerShell ---------- */
type hwRam struct {
	Speed, ConfiguredClockSpeed, SMBIOSMemoryType int
	PartNumber                                    string
}
type hwGpu struct {
	Name, DriverDate, PNPDeviceID string
}
type hwInfo struct {
	Ram []hwRam
	Gpu []hwGpu
}


func isDiscrete(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "nvidia") || strings.Contains(n, "geforce") || strings.Contains(n, "quadro") ||
		regexp.MustCompile(`radeon.*\b(rx|pro)\b`).MatchString(n) || strings.Contains(n, "arc a") || strings.Contains(n, "arc b")
}
func isIntegrated(name string) bool {
	n := strings.ToLower(name)
	if isDiscrete(n) {
		return false
	}
	return strings.Contains(n, "intel") || strings.Contains(n, "radeon(tm) graphics") || strings.Contains(n, "radeon graphics") ||
		strings.Contains(n, "vega")
}

/* ---------- 1. Память: XMP / EXPO ---------- */
var knownRamSpeeds = map[int]bool{2133: true, 2400: true, 2666: true, 2933: true, 3000: true, 3200: true, 3333: true, 3466: true, 3600: true,
	3733: true, 3800: true, 3866: true, 4000: true, 4133: true, 4266: true, 4400: true, 4800: true, 5200: true, 5600: true, 6000: true,
	6200: true, 6400: true, 6600: true, 6800: true, 7000: true, 7200: true, 7600: true, 8000: true, 8200: true, 8400: true}

// Паспортная частота комплекта из артикула: F5-6000J3038F16G → 6000, CMK16GX4M2B3200C16 → 3200, KF560C36 → 6000
func ratedFromPart(pn string) int {
	pn = strings.ToUpper(strings.TrimSpace(pn))
	if m := regexp.MustCompile(`^KF[45](\d{2})C`).FindStringSubmatch(pn); m != nil {
		v, _ := strconv.Atoi(m[1])
		return v * 100
	}
	best := 0
	for _, m := range regexp.MustCompile(`\d{4}`).FindAllString(pn, -1) {
		if v, _ := strconv.Atoi(m); knownRamSpeeds[v] && v > best {
			best = v
		}
	}
	return best
}

func checkRam(h hwInfo, laptop bool) FpsCheck {
	c := FpsCheck{ID: "ram", Title: "Частота оперативной памяти"}
	if len(h.Ram) == 0 {
		c.Status, c.Value, c.Hint = "info", "не удалось прочитать", "Windows не отдала сведения о памяти."
		return c
	}
	cur, rated, typ := 0, 0, 0
	for _, r := range h.Ram {
		cfg := r.ConfiguredClockSpeed
		if cfg > 0 && cfg < 1700 { // старые BIOS отдают МГц, а не МТ/с
			cfg *= 2
		}
		if cur == 0 || (cfg > 0 && cfg < cur) {
			cur = cfg
		}
		if v := ratedFromPart(r.PartNumber); v > rated {
			rated = v
		}
		if r.Speed > rated && knownRamSpeeds[r.Speed] {
			rated = r.Speed
		}
		typ = r.SMBIOSMemoryType
	}
	gen := map[int]string{26: "DDR4", 34: "DDR5"}[typ]
	c.Value = fmt.Sprintf("%d МГц", cur)
	if gen != "" {
		c.Value = gen + " · " + c.Value
	}
	expo := "XMP (Intel) или EXPO (AMD)"
	switch {
	case rated > cur+100:
		c.Status = "bad"
		c.Value = fmt.Sprintf("%d из %d МГц", cur, rated)
		c.Hint = "Память работает медленнее, чем рассчитана. В играх, где упор в процессор, это минус 10–20% FPS. Включите профиль " + expo + " в BIOS. Это одна галочка, Windows так сделать не может."
	case laptop:
		c.Status = "ok"
		c.Hint = "В ноутбуках частота памяти задана производителем."
	case (typ == 26 && cur <= 2666) || (typ == 34 && cur <= 4800):
		c.Status = "warn"
		c.Hint = "Похоже, профиль " + expo + " в BIOS выключен: игровые комплекты " + gen + " обычно быстрее (" + map[int]string{26: "3200–3600", 34: "6000 и выше"}[typ] + " МГц). Проверьте в BIOS. Включение даёт до 10–20% FPS в упоре в процессор."
	default:
		c.Status = "ok"
		c.Hint = "Память работает на своей скорости."
	}
	if c.Status != "ok" {
		c.Fix, c.FixTxt = "help:xmp", "Как включить"
	}
	return c
}

/* ---------- Экраны: WinAPI ---------- */
type displayDevice struct {
	Cb           uint32
	DeviceName   [32]uint16
	DeviceString [128]uint16
	StateFlags   uint32
	DeviceID     [128]uint16
	DeviceKey    [128]uint16
}
type devMode struct {
	DeviceName       [32]uint16
	SpecVersion      uint16
	DriverVersion    uint16
	Size             uint16
	DriverExtra      uint16
	Fields           uint32
	Position         [16]byte
	Color            int16
	Duplex           int16
	YResolution      int16
	TTOption         int16
	Collate          int16
	FormName         [32]uint16
	LogPixels        uint16
	BitsPerPel       uint32
	PelsWidth        uint32
	PelsHeight       uint32
	DisplayFlags     uint32
	DisplayFrequency uint32
	ICM              [8]uint32
}

var (
	user32              = syscall.NewLazyDLL("user32.dll")
	pEnumDisplayDevices = user32.NewProc("EnumDisplayDevicesW")
	pEnumDisplaySet     = user32.NewProc("EnumDisplaySettingsW")
	pChangeDisplaySet   = user32.NewProc("ChangeDisplaySettingsExW")
)

const (
	ddAttached = 0x1
	ddPrimary  = 0x4
	enumCur    = 0xFFFFFFFF // ENUM_CURRENT_SETTINGS
)

type screen struct {
	dev             string // \\.\DISPLAY1
	adapter         string // название видеокарты, к которой подключён экран
	primary         bool
	w, h, cur, best uint32
	bestMode        devMode
}

var (
	scrMu   sync.Mutex
	scrVal  []screen
	scrTime time.Time
)

// Список экранов нужен двум проверкам подряд — читаем один раз в секунду
func screens() []screen {
	scrMu.Lock()
	defer scrMu.Unlock()
	if time.Since(scrTime) < time.Second {
		return scrVal
	}
	scrVal, scrTime = screensRead(), time.Now()
	return scrVal
}

func screensRead() []screen {
	var res []screen
	for i := uint32(0); ; i++ {
		var d displayDevice
		d.Cb = uint32(unsafe.Sizeof(d))
		if r, _, _ := pEnumDisplayDevices.Call(0, uintptr(i), uintptr(unsafe.Pointer(&d)), 0); r == 0 {
			break
		}
		if d.StateFlags&ddAttached == 0 {
			continue
		}
		s := screen{dev: syscall.UTF16ToString(d.DeviceName[:]), adapter: syscall.UTF16ToString(d.DeviceString[:]), primary: d.StateFlags&ddPrimary != 0}
		name, _ := syscall.UTF16PtrFromString(s.dev)
		var cur devMode
		cur.Size = uint16(unsafe.Sizeof(cur))
		if r, _, _ := pEnumDisplaySet.Call(uintptr(unsafe.Pointer(name)), enumCur, uintptr(unsafe.Pointer(&cur))); r == 0 {
			continue
		}
		s.w, s.h, s.cur, s.best = cur.PelsWidth, cur.PelsHeight, cur.DisplayFrequency, cur.DisplayFrequency
		s.bestMode = cur
		for m := uint32(0); ; m++ {
			var dm devMode
			dm.Size = uint16(unsafe.Sizeof(dm))
			if r, _, _ := pEnumDisplaySet.Call(uintptr(unsafe.Pointer(name)), uintptr(m), uintptr(unsafe.Pointer(&dm))); r == 0 {
				break
			}
			// та же картинка (разрешение и цветность), без чересстрочных режимов
			if dm.PelsWidth == cur.PelsWidth && dm.PelsHeight == cur.PelsHeight && dm.BitsPerPel == cur.BitsPerPel &&
				dm.DisplayFlags&2 == 0 && dm.DisplayFrequency > s.best {
				s.best, s.bestMode = dm.DisplayFrequency, dm
			}
		}
		res = append(res, s)
	}
	return res
}

/* ---------- 2. Монитор подключён к материнской плате ---------- */
func checkCable(h hwInfo, laptop bool) (FpsCheck, bool) {
	if laptop {
		return FpsCheck{}, false // в ноутбуках экран всегда через встроенную графику — это нормально
	}
	var dgpu string
	for _, g := range h.Gpu {
		if isDiscrete(g.Name) {
			dgpu = g.Name
		}
	}
	if dgpu == "" {
		return FpsCheck{}, false
	}
	c := FpsCheck{ID: "cable", Title: "Куда подключён монитор", Status: "ok", Value: "к видеокарте", Hint: "Монитор подключён к " + dgpu + "."}
	for _, s := range screens() {
		if s.primary && isIntegrated(s.adapter) {
			c.Status = "bad"
			c.Value = "к материнской плате"
			c.Hint = "Основной монитор работает через встроенную графику (" + s.adapter + "), а не через " + dgpu + ". Игры могут идти в разы медленнее. Переткните кабель монитора в разъём видеокарты. Он ниже, на горизонтальной планке, а не рядом с USB."
		}
	}
	return c, true
}

/* ---------- 3. Частота обновления экрана ---------- */
func checkRefresh() FpsCheck {
	c := FpsCheck{ID: "refresh", Title: "Частота обновления экрана", Status: "ok"}
	ss := screens()
	if len(ss) == 0 {
		c.Status, c.Value, c.Hint = "info", "не удалось прочитать", "Windows не отдала сведения об экране."
		return c
	}
	var vals []string
	for _, s := range ss {
		vals = append(vals, fmt.Sprintf("%d Гц", s.cur))
		if s.best > s.cur {
			c.Status = "bad"
			c.Value = fmt.Sprintf("%d из %d Гц", s.cur, s.best)
			c.Hint = fmt.Sprintf("Монитор умеет %d Гц, а Windows выводит %d. Даже при высоком FPS вы видите только %d кадров в секунду. KERNEL переключит на максимум.", s.best, s.cur, s.cur)
			c.Fix, c.FixTxt = "refresh", fmt.Sprintf("Включить %d Гц", s.best)
			return c
		}
	}
	c.Value = strings.Join(vals, " · ")
	c.Hint = "Экран работает на максимальной частоте, которую отдаёт видеокарта. Если монитор должен уметь больше, подключите его кабелем DisplayPort или HDMI 2.0+."
	if ss[0].cur <= 60 {
		c.Status = "info"
	}
	return c
}

func applyMaxRefresh() Result {
	changed := 0
	for _, s := range screens() {
		if s.best <= s.cur {
			continue
		}
		name, _ := syscall.UTF16PtrFromString(s.dev)
		dm := s.bestMode
		dm.Fields = 0x80000 | 0x100000 | 0x400000 // ширина, высота, частота
		r, _, _ := pChangeDisplaySet.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&dm)), 0, 1 /*CDS_UPDATEREGISTRY*/, 0)
		scrMu.Lock()
		scrTime = time.Time{}
		scrMu.Unlock()
		if r == 0 {
			changed++
			logLine("OK", fmt.Sprintf("Экран %s: %d → %d Гц", s.dev, s.cur, s.best))
		} else {
			logLine("ERR", fmt.Sprintf("Экран %s: не удалось включить %d Гц (код %d)", s.dev, s.best, int32(r)))
		}
	}
	if changed == 0 {
		return errR("Не удалось сменить частоту экрана. Сделайте это вручную: Параметры → Дисплей → Расширенные параметры дисплея.")
	}
	return okR("Частота экрана выставлена на максимум. Вернуть можно в Параметры → Дисплей → Расширенные параметры дисплея.")
}

/* ---------- 4. VBS ---------- */
func checkVbs() FpsCheck {
	c := FpsCheck{ID: "vbs", Title: "Виртуализация безопасности (VBS)"}
	st := vbsStatusCached()
	switch st["status"] {
	case 2:
		c.Status, c.Value = "warn", "работает"
		c.Hint = "VBS отнимает в части игр 5–10% FPS и заметно портит 1% low. Отключение ослабляет защиту ядра. Решайте сами, подробности в «Ускорении»."
		c.Fix, c.FixTxt = "tweak:vbs", "Отключить"
	case 0, 1:
		c.Status, c.Value, c.Hint = "ok", "не работает", "VBS не тормозит игры."
	default:
		c.Status, c.Value, c.Hint = "info", "не удалось определить", ""
	}
	return c
}

/* ---------- 5. Питание ---------- */
const (
	powerSaver      = "a1841308-3541-4fab-bc81-f71556f20b4a"
	overlayBestPerf = "ded574b5-45a0-4f42-8737-46345c09c238"
	overlayBalanced = "00000000-0000-0000-0000-000000000000"
)

func checkPower(laptop bool) FpsCheck {
	c := FpsCheck{ID: "power", Title: "Питание", Status: "ok"}
	act := activePowerScheme()
	if act == powerSaver {
		c.Status, c.Value = "bad", "Экономия энергии"
		c.Hint = "Включена схема «Экономия энергии»: процессор и видеокарта режут частоты. KERNEL переключит на «Сбалансированную»."
		c.Fix, c.FixTxt = "powerplan", "Исправить"
		return c
	}
	if laptop {
		ov, ok := overlayScheme()
		if ok && ov != overlayBestPerf {
			c.Status, c.Value = "warn", "режим не максимальный"
			c.Hint = "На ноутбуке от сети режим питания Windows стоит не на «Максимальная производительность». Процессор и видеокарта получают меньше мощности. KERNEL переключит режим (ноутбук будет громче и теплее)."
			c.Fix, c.FixTxt = "laptoppower", "Включить максимум"
			return c
		}
		c.Value, c.Hint = "максимальная производительность", "Ноутбук работает на полную мощность."
		return c
	}
	c.Value = map[bool]string{true: "Максимальная производительность (KERNEL)", false: "без экономии"}[act == kernelScheme]
	c.Hint = "Схема питания не ограничивает частоты."
	return c
}

var (
	powrprof    = syscall.NewLazyDLL("powrprof.dll")
	pGetOverlay = powrprof.NewProc("PowerGetEffectiveOverlayScheme")
	pSetOverlay = powrprof.NewProc("PowerSetActiveOverlayScheme")
)

// Режим питания читается системой ~50 мс, поэтому держим ответ 10 секунд
var (
	ovMu   sync.Mutex
	ovVal  string
	ovOk   bool
	ovTime time.Time
)

func overlayScheme() (string, bool) {
	ovMu.Lock()
	defer ovMu.Unlock()
	if time.Since(ovTime) < 10*time.Second {
		return ovVal, ovOk
	}
	ovVal, ovOk = overlaySchemeRead()
	ovTime = time.Now()
	return ovVal, ovOk
}

func overlaySchemeRead() (string, bool) {
	if pGetOverlay.Find() != nil {
		return "", false
	}
	var g windows.GUID
	if r, _, _ := pGetOverlay.Call(uintptr(unsafe.Pointer(&g))); r != 0 {
		return "", false
	}
	return strings.ToLower(strings.Trim(g.String(), "{}")), true
}

func setOverlay(guid string) bool {
	if pSetOverlay.Find() != nil {
		return false
	}
	g, err := windows.GUIDFromString("{" + guid + "}")
	if err != nil {
		return false
	}
	r, _, _ := pSetOverlay.Call(uintptr(unsafe.Pointer(&g)))
	ovMu.Lock()
	ovTime = time.Time{} // перечитать после смены
	ovMu.Unlock()
	return r == 0
}

func applyLaptopPower() Result {
	if cur, ok := overlayScheme(); ok {
		origSave("overlay", cur)
	}
	if !setOverlay(overlayBestPerf) {
		return errR("Windows не дала сменить режим питания. Сделайте вручную: Параметры → Система → Питание → Режим питания → «Максимальная производительность».")
	}
	return okR("Режим питания: «Максимальная производительность». Вернуть: Параметры → Система → Питание.")
}

func applyPowerPlan() Result {
	run("powercfg.exe", "-setactive", balancedScheme)
	if activePowerScheme() == powerSaver {
		return errR("Не удалось сменить схему питания.")
	}
	return okR("Включена схема питания «Сбалансированная».")
}

/* ---------- 6. HAGS для RTX 40/50 ---------- */
func checkHags(h hwInfo) (FpsCheck, bool) {
	gpu := ""
	for _, g := range h.Gpu {
		if regexp.MustCompile(`(?i)rtx\s*[45]0\d0`).MatchString(g.Name) {
			gpu = g.Name
		}
	}
	if gpu == "" {
		return FpsCheck{}, false
	}
	c := FpsCheck{ID: "hags", Title: "Аппаратное планирование GPU (HAGS)"}
	if dwordIs("HKLM", `SYSTEM\CurrentControlSet\Control\GraphicsDrivers`, "HwSchMode", 2) {
		c.Status, c.Value, c.Hint = "ok", "включено", "Генерация кадров DLSS доступна."
		return c, true
	}
	c.Status, c.Value = "warn", "выключено"
	c.Hint = "У " + gpu + " без HAGS не включится генерация кадров DLSS (Frame Generation). А это самый большой прирост FPS в новых играх. Нужна перезагрузка."
	c.Fix, c.FixTxt = "tweak:hags", "Включить"
	return c, true
}

/* ---------- 7. Игровой режим и фоновая запись ---------- */
func checkGameMode() FpsCheck {
	c := FpsCheck{ID: "gamemode", Title: "Игровой режим и фоновая запись"}
	off := dwordIs("HKCU", `SOFTWARE\Microsoft\GameBar`, "AutoGameModeEnabled", 0)
	rec := dwordIs("HKCU", `SOFTWARE\Microsoft\Windows\CurrentVersion\GameDVR`, "HistoricalCaptureEnabled", 1)
	switch {
	case rec:
		c.Status, c.Value = "bad", "идёт фоновая запись"
		c.Hint = "Xbox Game Bar постоянно пишет «последние 30 секунд» игры. Это несколько процентов FPS и нагрузка на видеокарту."
		c.Fix, c.FixTxt = "tweak:gamedvr", "Выключить запись"
	case off:
		c.Status, c.Value = "warn", "игровой режим выключен"
		c.Hint = "Без игрового режима Windows может ставить обновления и давать приоритет фону во время игры."
		c.Fix, c.FixTxt = "tweak:gamemode", "Включить"
	default:
		c.Status, c.Value, c.Hint = "ok", "в порядке", "Игровой режим включён, фоновой записи нет."
	}
	return c
}

/* ---------- 8. Возраст драйвера видеокарты ---------- */
func checkDriverAge(h hwInfo) (FpsCheck, bool) {
	for _, g := range h.Gpu {
		if !isDiscrete(g.Name) || g.DriverDate == "" {
			continue
		}
		t, err := time.Parse("2006-01-02", g.DriverDate)
		if err != nil {
			continue
		}
		months := int(time.Since(t).Hours() / 24 / 30)
		c := FpsCheck{ID: "driver", Title: "Драйвер видеокарты", Value: "от " + t.Format("02.01.2006")}
		if months >= 6 {
			c.Status = "warn"
			c.Hint = fmt.Sprintf("Драйверу %s около %d мес. В новых драйверах есть оптимизации под свежие игры, иногда +5–15%% FPS именно в них. Скачайте последний с официального сайта.", g.Name, months)
			c.Fix, c.FixTxt = "url:"+driverSite(g.Name), "Сайт драйверов"
		} else {
			c.Status, c.Hint = "ok", "Драйвер "+g.Name+" свежий."
		}
		return c, true
	}
	return FpsCheck{}, false
}

// Официальная страница драйверов производителя видеокарты
func driverSite(gpu string) string {
	n := strings.ToLower(gpu)
	switch {
	case strings.Contains(n, "nvidia") || strings.Contains(n, "geforce"):
		return "https://www.nvidia.com/ru-ru/geforce/drivers/"
	case strings.Contains(n, "radeon"):
		return "https://www.amd.com/ru/support/download/drivers.html"
	default:
		return "https://www.intel.ru/content/www/ru/ru/download-center/home.html"
	}
}

/* ---------- 9. Место на системном диске ---------- */
func checkDisk() FpsCheck {
	c := FpsCheck{ID: "disk", Title: "Место на системном диске"}
	root, _ := syscall.UTF16PtrFromString(os.Getenv("SystemDrive") + `\`)
	var free, total, tfree uint64
	if windows.GetDiskFreeSpaceEx(root, &free, &total, &tfree) != nil || total == 0 {
		c.Status, c.Value = "info", "не удалось прочитать"
		return c
	}
	gb := float64(free) / (1 << 30)
	c.Value = fmt.Sprintf("свободно %.0f ГБ", gb)
	if gb < 15 {
		c.Status = "warn"
		c.Hint = "Когда на диске C: почти нет места, игры фризят при подгрузке и компиляции шейдеров, а Windows не может расширить файл подкачки."
		c.Fix, c.FixTxt = "tab:clean", "Очистить"
	} else {
		c.Status, c.Hint = "ok", "Места хватает."
	}
	return c
}

/* ---------- Исправление из проверки ---------- */
func apiFpsFix(id string) Result {
	switch id {
	case "refresh":
		return applyMaxRefresh()
	case "laptoppower":
		return applyLaptopPower()
	case "powerplan":
		return applyPowerPlan()
	}
	if strings.HasPrefix(id, "tweak:") {
		ensureTweaks()
		t := findTweak(strings.TrimPrefix(id, "tweak:"))
		if t == nil {
			return errR("Неизвестное действие")
		}
		rpErr := createRestorePoint()
		safe(t.Name, t.apply)
		return Result{true, "Готово: " + t.Name + "." + map[bool]string{true: " Заработает после перезагрузки.", false: ""}[t.Reboot] + restoreNote(rpErr)}
	}
	return errR("Неизвестное действие")
}
