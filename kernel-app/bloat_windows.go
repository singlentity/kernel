package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

/* ===== OneDrive: полное удаление ===== */

func oneDriveExe() string {
	for _, p := range []string{
		filepath.Join(os.Getenv("LOCALAPPDATA"), `Microsoft\OneDrive\OneDrive.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft OneDrive\OneDrive.exe`),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft OneDrive\OneDrive.exe`),
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
func oneDriveInstalled() bool { return oneDriveExe() != "" }

// Все найденные установщики OneDrive (системный и из папки установленной версии)
func oneDriveSetups() []string {
	var res []string
	win := os.Getenv("WINDIR")
	for _, p := range []string{win + `\System32\OneDriveSetup.exe`, win + `\SysWOW64\OneDriveSetup.exe`} {
		if _, err := os.Stat(p); err == nil {
			res = append(res, p)
		}
	}
	for _, base := range []string{
		filepath.Join(os.Getenv("LOCALAPPDATA"), `Microsoft\OneDrive`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft OneDrive`),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft OneDrive`),
	} {
		m, _ := filepath.Glob(filepath.Join(base, `*\OneDriveSetup.exe`))
		res = append(res, m...)
	}
	return res
}

func removeOneDrive() Result {
	if !oneDriveInstalled() {
		blockOneDrive()
		return okR("OneDrive уже удалён. Повторная установка заблокирована.")
	}
	logLine("INFO", "=== Удаление OneDrive ===")
	run("taskkill.exe", "/f", "/im", "OneDrive.exe")
	for _, s := range oneDriveSetups() {
		args := []string{"/uninstall"}
		if strings.Contains(strings.ToLower(s), strings.ToLower(os.Getenv("ProgramFiles"))) {
			args = append(args, "/allusers")
		}
		run(s, args...)
	}
	time.Sleep(2 * time.Second)
	blockOneDrive()
	if oneDriveInstalled() {
		return errR("Деинсталлятор OneDrive отработал, но программа осталась: " + oneDriveExe() + ". Удалите её через Параметры → Приложения.")
	}
	return okR("OneDrive удалён. Файлы из папки OneDrive остались на диске в " + filepath.Join(os.Getenv("USERPROFILE"), "OneDrive") + ".")
}

// Не даём OneDrive вернуться: политика, пункт в Проводнике, автоустановка для новых пользователей
func blockOneDrive() {
	regDword("HKLM", `SOFTWARE\Policies\Microsoft\Windows\OneDrive`, "DisableFileSyncNGSC", 1)
	regDword("HKCU", `Software\Classes\CLSID\{018D5C66-4533-4307-9B53-224DE2ED1FE6}`, "System.IsPinnedToNameSpaceTree", 0)
	regDeleteValueNative("HKCU", `Software\Microsoft\Windows\CurrentVersion\Run`, "OneDrive")
	def := filepath.Join(os.Getenv("SystemDrive")+`\`, `Users\Default\NTUSER.DAT`)
	if _, err := os.Stat(def); err == nil {
		if _, err := run("reg.exe", "load", `HKU\KernelDefault`, def); err == nil {
			run("reg.exe", "delete", `HKU\KernelDefault\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", "OneDriveSetup", "/f")
			run("reg.exe", "unload", `HKU\KernelDefault`)
		}
	}
	logLine("OK", "OneDrive: повторная установка и автозапуск заблокированы")
}

/* ===== Автозагрузка программ ===== */
// Выключаем так же, как Диспетчер задач: отметка в StartupApproved. Программа не удаляется,
// включить обратно можно здесь же или в Диспетчере задач.

type startupSrc struct {
	id, root, runKey, approved, folder string
}

const approvedBase = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\`

func startupSources() []startupSrc {
	return []startupSrc{
		{"hkcu", "HKCU", `Software\Microsoft\Windows\CurrentVersion\Run`, approvedBase + "Run", ""},
		{"hklm", "HKLM", `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, approvedBase + "Run", ""},
		{"hklm32", "HKLM", `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`, approvedBase + "Run32", ""},
		{"ufold", "HKCU", "", approvedBase + "StartupFolder", filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\Startup`)},
		{"cfold", "HKLM", "", approvedBase + "StartupFolder", filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs\StartUp`)},
	}
}

type StartupItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Cmd  string `json:"cmd"`
	On   bool   `json:"on"`
	All  bool   `json:"all"` // для всех пользователей
}

func startupEnabled(root, approved, name string) bool {
	b, ok := regReadBinary(root, approved, name)
	return !ok || len(b) == 0 || b[0]&1 == 0 // 02/06 — включено, 03/07 — выключено
}

func apiStartupList() []StartupItem {
	var res []StartupItem
	for _, s := range startupSources() {
		if s.folder == "" {
			for name, cmd := range regStringValues(s.root, s.runKey) {
				if strings.TrimSpace(cmd) == "" {
					continue
				}
				res = append(res, StartupItem{ID: s.id + "|" + name, Name: name, Cmd: cmd, On: startupEnabled(s.root, s.approved, name), All: s.root == "HKLM"})
			}
			continue
		}
		es, _ := os.ReadDir(s.folder)
		for _, e := range es {
			n := e.Name()
			if strings.EqualFold(n, "desktop.ini") || e.IsDir() {
				continue
			}
			res = append(res, StartupItem{ID: s.id + "|" + n, Name: strings.TrimSuffix(n, filepath.Ext(n)), Cmd: filepath.Join(s.folder, n), On: startupEnabled(s.root, s.approved, n), All: s.root == "HKLM"})
		}
	}
	sort.Slice(res, func(i, j int) bool { return strings.ToLower(res[i].Name) < strings.ToLower(res[j].Name) })
	return res
}

func apiStartupSet(id string, on bool) Result {
	p := strings.SplitN(id, "|", 2)
	if len(p) != 2 {
		return errR("Неизвестный пункт автозагрузки")
	}
	for _, s := range startupSources() {
		if s.id != p[0] {
			continue
		}
		val := make([]byte, 12)
		if on {
			val[0] = 2
		} else {
			val[0] = 3
			// время отключения (FILETIME), как пишет Диспетчер задач
			ft := uint64(time.Now().UnixNano()/100) + 116444736000000000
			binary.LittleEndian.PutUint64(val[4:], ft)
		}
		if err := regWriteBinaryNative(s.root, s.approved, p[1], val); err != nil {
			return errR("Не удалось изменить автозагрузку: " + err.Error())
		}
		if startupEnabled(s.root, s.approved, p[1]) != on {
			return errR("Windows не дала изменить автозагрузку «" + p[1] + "»")
		}
		state := map[bool]string{true: "включена", false: "выключена"}[on]
		logLine("OK", fmt.Sprintf("Автозагрузка «%s» %s", p[1], state))
		return Result{true, ""}
	}
	return errR("Неизвестный пункт автозагрузки")
}
