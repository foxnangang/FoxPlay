package app

import "douyin/internal/appdirs"

func init() {
	appdirs.SetResolver(func() (string, string) {
		return activeConfigRoot(), activeCacheRoot()
	})
}
