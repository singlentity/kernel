package main

import (
	"fmt"
	"io"
	"os"
	"syscall"
	"unsafe"
)

/* ===== HTTP через WinINet (встроен в Windows) =====
   Вместо net/http из Go: exe легче на несколько мегабайт, а прокси, сертификаты и TLS
   берутся системные — так же, как у браузера. */

var (
	wininet              = syscall.NewLazyDLL("wininet.dll")
	pInternetOpen        = wininet.NewProc("InternetOpenW")
	pInternetOpenUrl     = wininet.NewProc("InternetOpenUrlW")
	pInternetReadFile    = wininet.NewProc("InternetReadFile")
	pInternetCloseHandle = wininet.NewProc("InternetCloseHandle")
	pHttpQueryInfo       = wininet.NewProc("HttpQueryInfoW")
	pInternetSetOption   = wininet.NewProc("InternetSetOptionW")
)

const (
	inetFlagReload       = 0x80000000
	inetFlagNoCacheWrite = 0x04000000
	inetFlagSecure       = 0x00800000
	inetFlagNoAutoRedir  = 0x00200000
	inetFlagNoUI         = 0x00000200
	inetFlagNoCookies    = 0x00080000
	httpQueryStatusCode  = 19
	httpQueryLocation    = 33
	httpQueryFlagNumber  = 0x20000000
	optConnectTimeout    = 2
	optReceiveTimeout    = 6
)

type inetResp struct {
	h        uintptr
	sess     uintptr
	Status   int
	Location string
}

func (r *inetResp) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	var n uint32
	ok, _, err := pInternetReadFile.Call(r.h, uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return 0, fmt.Errorf("обрыв загрузки: %v", err)
	}
	if n == 0 {
		return 0, io.EOF
	}
	return int(n), nil
}

func (r *inetResp) Close() {
	pInternetCloseHandle.Call(r.h)
	pInternetCloseHandle.Call(r.sess)
}

// inetOpen открывает URL. headers — дополнительные заголовки «Имя: значение».
func inetOpen(url, userAgent string, redirect bool, headers ...string) (*inetResp, error) {
	ua, _ := syscall.UTF16PtrFromString(userAgent)
	sess, _, err := pInternetOpen.Call(uintptr(unsafe.Pointer(ua)), 0 /*PRECONFIG: системный прокси*/, 0, 0, 0)
	if sess == 0 {
		return nil, fmt.Errorf("WinINet: %v", err)
	}
	ms := uint32(30000)
	pInternetSetOption.Call(sess, optConnectTimeout, uintptr(unsafe.Pointer(&ms)), 4)
	pInternetSetOption.Call(sess, optReceiveTimeout, uintptr(unsafe.Pointer(&ms)), 4)

	hdr := ""
	for _, h := range headers {
		hdr += h + "\r\n"
	}
	u, _ := syscall.UTF16PtrFromString(url)
	var hp *uint16
	if hdr != "" {
		hp, _ = syscall.UTF16PtrFromString(hdr)
	}
	flags := uintptr(inetFlagReload | inetFlagNoCacheWrite | inetFlagSecure | inetFlagNoUI | inetFlagNoCookies)
	if !redirect {
		flags |= inetFlagNoAutoRedir
	}
	h, _, err := pInternetOpenUrl.Call(sess, uintptr(unsafe.Pointer(u)), uintptr(unsafe.Pointer(hp)), uintptr(len(hdr)), flags, 0)
	if h == 0 {
		pInternetCloseHandle.Call(sess)
		return nil, fmt.Errorf("нет соединения: %v", err)
	}
	r := &inetResp{h: h, sess: sess}
	var code, size uint32 = 0, 4
	pHttpQueryInfo.Call(h, httpQueryStatusCode|httpQueryFlagNumber, uintptr(unsafe.Pointer(&code)), uintptr(unsafe.Pointer(&size)), 0)
	r.Status = int(code)
	buf := make([]uint16, 2048)
	size = uint32(len(buf) * 2)
	if ok, _, _ := pHttpQueryInfo.Call(h, httpQueryLocation, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0); ok != 0 {
		r.Location = syscall.UTF16ToString(buf)
	}
	return r, nil
}

// httpGet — тело ответа целиком (для JSON и небольших страниц)
func httpGet(url, userAgent string, headers ...string) (int, []byte, error) {
	r, err := inetOpen(url, userAgent, true, headers...)
	if err != nil {
		return 0, nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, 32<<20))
	return r.Status, b, err
}

// httpLocation — куда редиректит адрес (без перехода)
func httpLocation(url, userAgent string) (string, error) {
	r, err := inetOpen(url, userAgent, false)
	if err != nil {
		return "", err
	}
	defer r.Close()
	return r.Location, nil
}

// httpDownload — файл на диск через .part, чтобы недокачанный не выглядел готовым
func httpDownload(url, dst, userAgent string) error {
	r, err := inetOpen(url, userAgent, true)
	if err != nil {
		return err
	}
	defer r.Close()
	if r.Status != 200 {
		return fmt.Errorf("сервер ответил %d", r.Status)
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, r)
	f.Close()
	if err != nil || n < 100*1024 {
		os.Remove(tmp)
		return fmt.Errorf("загрузка прервана")
	}
	return os.Rename(tmp, dst)
}
