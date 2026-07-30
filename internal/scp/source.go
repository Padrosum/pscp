package scp

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const Host = "scp-wiki.wikidot.com"

var (
	numberPattern = regexp.MustCompile(`(?i)^(?:scp-)?([0-9]{1,6})$`)
	slugPattern   = regexp.MustCompile(`^scp-[0-9]{1,6}$`)
)

type Source struct {
	Slug string
	URL  *url.URL
}

func Parse(input string) (Source, error) {
	input = strings.TrimSpace(input)
	if m := numberPattern.FindStringSubmatch(input); m != nil {
		n, _ := strconv.Atoi(m[1])
		slug := fmt.Sprintf("scp-%d", n)
		u, _ := url.Parse("https://" + Host + "/" + slug)
		return Source{Slug: slug, URL: u}, nil
	}
	u, err := url.Parse(input)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return Source{}, errors.New("girdi bir SCP numarası veya geçerli SCP Wiki URL'si olmalıdır")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return Source{}, errors.New("yalnızca HTTPS SCP Wiki URL'leri desteklenir")
	}
	host := strings.ToLower(u.Hostname())
	if host != Host || u.Port() != "" || net.ParseIP(host) != nil {
		return Source{}, fmt.Errorf("izin verilmeyen alan adı: yalnızca %s kabul edilir", Host)
	}
	if u.User != nil || u.RawQuery != "" {
		return Source{}, errors.New("kullanıcı bilgisi veya sorgu parametresi içeren URL desteklenmez")
	}
	slug := strings.Trim(strings.ToLower(u.EscapedPath()), "/")
	if strings.Contains(slug, "/") || !slugPattern.MatchString(slug) {
		return Source{}, errors.New("desteklenmeyen sayfa: yalnızca scp-NNN sayfaları desteklenir")
	}
	canonical, _ := url.Parse("https://" + Host + "/" + slug)
	return Source{Slug: slug, URL: canonical}, nil
}
