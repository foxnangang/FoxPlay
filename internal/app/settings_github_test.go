package app

import "testing"

func TestSettingsGitHubHome(t *testing.T) {
	t.Parallel()
	var opened string
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}, settingsOpen: true, settingsWasOpen: true, settingsPage: settingsAbout, openExternalURL: func(url string) error { opened = url; return nil }})
	tt := newTester(a)
	tt.Frame()
	if err := tt.Click(tl("GitHub 主页")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if opened != "https://github.com/foxnangang/FoxPlay" {
		t.Fatalf("opened %q", opened)
	}
}


func TestSettingsGitHubStarInHeaderOpensRepo(t *testing.T) {
	t.Parallel()
	var opened string
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}, settingsOpen: true, settingsWasOpen: true, settingsPage: settingsModes, openExternalURL: func(url string) error { opened = url; return nil }})
	tt := newTester(a)
	tt.Frame()
	if err := tt.Click("Star"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if opened != githubRepoURL {
		t.Fatalf("opened %q", opened)
	}
}

