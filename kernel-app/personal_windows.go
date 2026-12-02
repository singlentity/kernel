package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

/* ===== «Старт»: обои KERNEL, пустой Пуск, мелкие значки, корзина в Пуске ===== */

const (
	advPath      = `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\Advanced`
	explorerPol  = `SOFTWARE\Policies\Microsoft\Windows\Explorer`
	desktopPath  = `Control Panel\Desktop`
	recycleLnkNm = `Корзина.lnk`
)

/* ---------- Обои KERNEL (вшиты в exe, 3840×2160) ---------- */

func kernelWallpaperPath() string { return filepath.Join(kernDir, "kernel-wallpaper.png") }

func setWallpaperFile(path string, style string) bool {
	reg("add", `HKCU\`+desktopPath, "/v", "WallpaperStyle", "/t", "REG_SZ", "/d", style, "/f")
	reg("add", `HKCU\`+desktopPath, "/v", "TileWallpaper", "/t", "REG_SZ", "/d", "0", "/f")
	p, _ := syscall.UTF16PtrFromString(path)
	r, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("SystemParametersInfoW").Call(0x14 /*SPI_SETDESKWALLPAPER*/, 0, uintptr(unsafe.Pointer(p)), 3 /*SPIF_UPDATEINIFILE|SPIF_SENDCHANGE*/)
	return r != 0
}

func applyKernelWallpaper() {
	data, err := assets.ReadFile("assets/wallpaper.png")
	if err != nil {
		panic("обои не найдены внутри KERNEL")
	}
	dst := kernelWallpaperPath()
	if err := os.WriteFile(dst, data, 0644); err != nil {
		panic("не удалось сохранить обои: " + err.Error())
	}
	if cur, ok := regReadString("HKCU", desktopPath, "Wallpaper"); ok && !strings.EqualFold(cur, dst) {
		origSave("wallpaper", cur)
	}
	// «Вписать» + фон того же цвета: на 16:9 картинка во весь экран, на вертикальном
	// или нестандартном мониторе логотип не обрезается — поля сливаются с фоном.
	reg("add", `HKCU\Control Panel\Colors`, "/v", "Background", "/t", "REG_SZ", "/d", "12 12 12", "/f")
	if !setWallpaperFile(dst, "6") {
		panic("Windows не дала сменить обои")
	}
}

func revertKernelWallpaper() {
	back := os.Getenv("WINDIR") + `\Web\Wallpaper\Windows\img0.jpg`
	if v, ok := origTake("wallpaper"); ok && v != "" {
		if _, err := os.Stat(v); err == nil {
			back = v
		}
	}
	setWallpaperFile(back, "10")
}

func kernelWallpaperOn() bool {
	cur, _ := regReadString("HKCU", desktopPath, "Wallpaper")
	return strings.EqualFold(cur, kernelWallpaperPath())
}

/* ---------- Корзина в Пуске ---------- */

func recycleLnkPath() string {
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, `Microsoft\Windows\Start Menu\Programs`, recycleLnkNm)
}

/* ---------- Пустой Пуск ---------- */
// Политика Windows 11 «Configure Start Pins» (24H2+): закреплённым остаётся только Корзина.
// applyOnce=true — список применяется один раз при входе, дальше можно закреплять что угодно.
func emptyStartJSON() string {
	p := strings.ReplaceAll(recycleLnkPath(), `\`, `\\`)
	return `{"applyOnce":true,"pinnedList":[{"desktopAppLink":"` + p + `"}]}`
}

func applyEmptyStart() {
	pinRecycleToStart()
	j := emptyStartJSON()
	for _, root := range []string{`HKLM`, `HKCU`} {
		if err := regWriteStringNative(root, explorerPol, "ConfigureStartPins", j); err != nil {
			reg("add", root+`\`+explorerPol, "/v", "ConfigureStartPins", "/t", "REG_SZ", "/d", j, "/f")
		}
	}
	// заодно — без рекомендаций и «недавних»
	regDword("HKLM", explorerPol, "HideRecommendedSection", 1)
	regDword("HKCU", advPath, "Start_TrackDocs", 0)
	regDword("HKCU", advPath, "Start_TrackProgs", 0)
	regDword("HKCU", advPath, "Start_IrisRecommendations", 0)
	run("taskkill.exe", "/f", "/im", "StartMenuExperienceHost.exe")
}

func revertEmptyStart() {
	regDel("HKLM", explorerPol, "ConfigureStartPins")
	regDel("HKCU", explorerPol, "ConfigureStartPins")
	run("taskkill.exe", "/f", "/im", "StartMenuExperienceHost.exe")
}

func emptyStartOn() bool {
	v, ok := regReadString("HKLM", explorerPol, "ConfigureStartPins")
	return ok && strings.Contains(v, `"pinnedList"`)
}

/* ---------- Мелкие значки на панели задач ---------- */
// Windows 11 24H2+: «Показывать маленькие кнопки панели задач» = Всегда (IconSizePreference=0).
// Windows 10: TaskbarSmallIcons=1.
func applySmallIcons() {
	regDwordBackup("HKCU", advPath, "IconSizePreference", 0)
	regDwordBackup("HKCU", advPath, "TaskbarSmallIcons", 1)
}
func revertSmallIcons() {
	regDwordRestore("HKCU", advPath, "IconSizePreference")
	regDwordRestore("HKCU", advPath, "TaskbarSmallIcons")
}
func smallIconsOn() bool {
	return dwordIs("HKCU", advPath, "IconSizePreference", 0) || dwordIs("HKCU", advPath, "TaskbarSmallIcons", 1)
}

/* ---------- Пустая панель задач ---------- */
// Убирает закреплённые Edge, Store и прочее. Перед этим сохраняем список, чтобы откат вернул его.
const taskbandKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\Taskband`

func taskbarPinsDir() string {
	return filepath.Join(os.Getenv("APPDATA"), `Microsoft\Internet Explorer\Quick Launch\User Pinned\TaskBar`)
}
func taskbarBackupDir() string { return filepath.Join(kernDir, "taskbar-backup") }

func applyEmptyTaskbar() {
	bk := taskbarBackupDir()
	if _, err := os.Stat(bk); err != nil { // бэкап делаем один раз — с исходного состояния
		os.MkdirAll(bk, 0755)
		run("reg.exe", "export", taskbandKey, filepath.Join(bk, "taskband.reg"), "/y")
		if es, err := os.ReadDir(taskbarPinsDir()); err == nil {
			for _, e := range es {
				if b, err := os.ReadFile(filepath.Join(taskbarPinsDir(), e.Name())); err == nil {
					os.WriteFile(filepath.Join(bk, e.Name()), b, 0644)
				}
			}
		}
	}
	run("reg.exe", "delete", taskbandKey, "/f")
	if es, err := os.ReadDir(taskbarPinsDir()); err == nil {
		for _, e := range es {
			if strings.HasSuffix(strings.ToLower(e.Name()), ".lnk") {
				os.Remove(filepath.Join(taskbarPinsDir(), e.Name()))
			}
		}
	}
}

func revertEmptyTaskbar() {
	bk := taskbarBackupDir()
	if _, err := os.Stat(filepath.Join(bk, "taskband.reg")); err != nil {
		return
	}
	run("reg.exe", "import", filepath.Join(bk, "taskband.reg"))
	if es, err := os.ReadDir(bk); err == nil {
		os.MkdirAll(taskbarPinsDir(), 0755)
		for _, e := range es {
			if strings.HasSuffix(strings.ToLower(e.Name()), ".lnk") {
				if b, err := os.ReadFile(filepath.Join(bk, e.Name())); err == nil {
					os.WriteFile(filepath.Join(taskbarPinsDir(), e.Name()), b, 0644)
				}
			}
		}
	}
	os.RemoveAll(bk)
}

func emptyTaskbarOn() bool {
	if _, err := os.Stat(filepath.Join(taskbarBackupDir(), "taskband.reg")); err != nil {
		return false
	}
	es, _ := os.ReadDir(taskbarPinsDir())
	for _, e := range es {
		if strings.HasSuffix(strings.ToLower(e.Name()), ".lnk") {
			return false
		}
	}
	return true
}
