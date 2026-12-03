package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

/* ===== Ускорение KERNEL: без лишних запусков reg.exe / sc.exe / schtasks / PowerShell ===== */

// reg — совместимая обёртка над «reg.exe add/delete»: пишет напрямую в реестр.
// Запуск reg.exe стоит 30–50 мс, прямая запись — микросекунды. Непонятные команды уходят в reg.exe.
func reg(args ...string) error {
	if len(args) >= 2 && strings.EqualFold(args[0], "add") {
		if err := regAddNative(args[1], args[2:]); err == nil {
			return nil
		}
	}
	_, err := run("reg.exe", args...)
	return err
}

func splitRegPath(full string) (string, string, bool) {
	i := strings.Index(full, `\`)
	if i < 0 {
		return "", "", false
	}
	root := strings.ToUpper(full[:i])
	switch root {
	case "HKEY_CURRENT_USER":
		root = "HKCU"
	case "HKEY_LOCAL_MACHINE":
		root = "HKLM"
	case "HKCU", "HKLM", "HKCR", "HKU":
	default:
		return "", "", false
	}
	return root, full[i+1:], true
}

func regAddNative(key string, rest []string) error {
	root, path, ok := splitRegPath(key)
	if !ok {
		return os.ErrInvalid
	}
	name, typ, data, def := "", "REG_SZ", "", false
	for i := 0; i < len(rest); i++ {
		switch strings.ToLower(rest[i]) {
		case "/v":
			i++
			name = rest[i]
		case "/ve":
			def = true
		case "/t":
			i++
			typ = strings.ToUpper(rest[i])
		case "/d":
			i++
			data = rest[i]
		case "/f":
		default:
			return os.ErrInvalid
		}
	}
	if name == "" && !def {
		return os.ErrInvalid
	}
	k, _, err := registry.CreateKey(regRoot(root), path, registry.SET_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return err
	}
	defer k.Close()
	switch typ {
	case "REG_SZ":
		return k.SetStringValue(name, data)
	case "REG_DWORD":
		v, err := strconv.ParseUint(data, 0, 32)
		if err != nil {
			return err
		}
		return k.SetDWordValue(name, uint32(v))
	case "REG_BINARY":
		b := make([]byte, len(data)/2)
		for i := range b {
			v, err := strconv.ParseUint(data[2*i:2*i+2], 16, 8)
			if err != nil {
				return err
			}
			b[i] = byte(v)
		}
		return k.SetBinaryValue(name, b)
	}
	return os.ErrInvalid
}

/* ---------- Службы: остановка через диспетчер служб, без sc.exe ---------- */

func svcStop(names ...string) {
	m, err := mgr.Connect()
	if err != nil {
		for _, n := range names {
			run("sc.exe", "stop", n)
		}
		return
	}
	defer m.Disconnect()
	var wg sync.WaitGroup
	for _, n := range names {
		s, err := m.OpenService(n)
		if err != nil {
			continue
		}
		wg.Add(1)
		go func(s *mgr.Service) { // все службы останавливаются одновременно
			defer wg.Done()
			defer s.Close()
			s.Control(svc.Stop)
		}(s)
	}
	wg.Wait()
}

func svcStart(name string) {
	m, err := mgr.Connect()
	if err != nil {
		run("sc.exe", "start", name)
		return
	}
	defer m.Disconnect()
	if s, err := m.OpenService(name); err == nil {
		s.Start()
		s.Close()
	}
}

/* ---------- Задачи планировщика: состояние из XML-файла задачи ---------- */

func taskXML(task string) (string, bool) {
	p := filepath.Join(os.Getenv("WINDIR"), "System32", "Tasks", strings.TrimPrefix(task, `\`))
	b, err := os.ReadFile(p)
	if err != nil {
		return "", false
	}
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE { // UTF-16 LE
		u := make([]uint16, (len(b)-2)/2)
		for i := range u {
			u[i] = uint16(b[2+2*i]) | uint16(b[3+2*i])<<8
		}
		return string(utf16.Decode(u)), true
	}
	return string(b), true
}

/* ---------- Кэш тяжёлых данных с прогревом на старте ---------- */

var (
	pkgMu   sync.Mutex
	pkgTime time.Time
)

// Список приложений Microsoft Store нельзя надёжно прочитать без PowerShell,
// поэтому держим его в кэше и обновляем в фоне при запуске и после удаления.
func pkgsFresh() bool {
	pkgMu.Lock()
	defer pkgMu.Unlock()
	return installedPkgs != nil && time.Since(pkgTime) < 5*time.Minute
}

var (
	vbsOnce sync.Once
	vbsData map[string]interface{}
)

// VBS меняется только после перезагрузки — опрашиваем один раз за запуск
func vbsStatusCached() map[string]interface{} {
	vbsOnce.Do(func() { vbsData = vbsStatusRead() })
	return vbsData
}

// Прогрев: пока открывается окно, в фоне собираем всё, что медленно читается
func warmup() {
	run := func(f func()) {
		go func() {
			defer func() { recover() }()
			f()
		}()
	}
	run(func() { apiSysInfo() })
	run(func() { vbsStatusCached() })
	run(func() { refreshInstalled() })
	run(func() { ensureTweaks() })
	run(func() { desktopDir() })
	run(func() { overlayScheme() })
}

/* ---------- Рабочий стол без PowerShell ---------- */

func desktopKnownFolder() string {
	p, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
	if err != nil {
		return ""
	}
	return p
}

/* ---------- Параллельное применение ---------- */

// Твики независимы друг от друга, поэтому применяем до 6 одновременно
func parallel(items []func()) {
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for _, f := range items {
		wg.Add(1)
		sem <- struct{}{}
		go func(f func()) {
			defer wg.Done()
			defer func() { <-sem }()
			f()
		}(f)
	}
	wg.Wait()
}
