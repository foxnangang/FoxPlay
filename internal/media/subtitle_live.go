//go:build (darwin && !ios) || windows || (linux && !android && !foxplay_web)

package media

func (l *Live) subtitleSource() subtitleLocation {
	if l == nil {
		return subtitleLocation{}
	}
	return l.subtitleInput
}
