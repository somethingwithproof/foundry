// SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
// SPDX-License-Identifier: Apache-2.0

package i18n

import (
	"testing"
	"testing/fstest"
)

func TestDefaultCatalog(t *testing.T) {
	reset := func() {
		defaultMu.Lock()
		defaultCatalog = nil
		defaultMu.Unlock()
	}
	t.Cleanup(reset)
	for _, key := range []string{"LC_MESSAGES", "LANG"} {
		t.Setenv(key, "")
	}

	reset()
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	if got := Default().Locale(); got != "de" {
		t.Errorf("first use picked %q, want de from the environment", got)
	}
	if got, want := T("err.unknown_command", "x"), New("de").T("err.unknown_command", "x"); got != want {
		t.Errorf("T = %q, want %q", got, want)
	}
	if got := Init("ar").Locale(); got != "ar" || !Default().IsRTL() {
		t.Errorf("override picked %q, want right-to-left ar", got)
	}

	t.Setenv("LC_ALL", "")
	if got := Init(" ").Locale(); got != "en" {
		t.Errorf("no locale settings picked %q, want en", got)
	}
}

func TestMissingTranslations(t *testing.T) {
	t.Parallel()
	c := &Catalog{messages: map[string]string{}, fallback: map[string]string{"known": "English %s"}}
	if got := c.T("known", "text"); got != "English text" {
		t.Errorf("fallback = %q", got)
	}
	if got := c.T("unknown.key"); got != "unknown.key" {
		t.Errorf("unknown key = %q", got)
	}
}

func TestReadMessages(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{
		"locales/xx.json":  {Data: []byte(`{"key": "value"}`)},
		"locales/bad.json": {Data: []byte(`{`)},
	}
	if got := readMessages(files, "xx"); got["key"] != "value" {
		t.Errorf("got %v", got)
	}
	for _, locale := range []string{"bad", "missing"} {
		if got := readMessages(files, locale); got != nil {
			t.Errorf("%s: got %v, want nil", locale, got)
		}
	}
}

func TestResolveUncommonTags(t *testing.T) {
	t.Parallel()
	for tag, want := range map[string]string{
		".UTF-8":          "en",
		"zh-Hans-MY":      "zh-CN",
		"zh-Hant-MY":      "zh-TW",
		"zh-XX":           "zh-CN",
		"de-AT":           "de",
		"tlh":             "en",
		"sr_RS.UTF-8@lat": "sr",
	} {
		if got := ResolveLocale(tag); got != want {
			t.Errorf("ResolveLocale(%q) = %q, want %q", tag, got, want)
		}
	}
}
