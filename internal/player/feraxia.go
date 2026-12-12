package player

import "vinyl/internal/spotify"

// Disconnect invalidates queued player callbacks before the profile is cleared.
func (p *Player) Disconnect() {
	p.gen++
	p.lyricsGen++
	p.cools++
	p.endRadio()
	p.CloseWeb()
	if p.Video != nil {
		p.Video.Close()
		p.Video = nil
	}
	p.track, p.media, p.queue, p.order = nil, nil, nil, nil
	p.at = -1
	p.loading, p.playing, p.waiting, p.cooling = false, false, false, false
	p.lyrics, p.lyricsLoaded = nil, false
	p.ahead.id, p.ahead.lines = "", nil
	p.upNext.id, p.upNext.m = "", nil
	p.pending = 0
	p.sync()
}

// RemoveUpcoming takes a play-order position. Keep the original queue order for unshuffle.
func (p *Player) RemoveUpcoming(index int, rest bool) bool {
	if index <= p.at || index >= len(p.order) || p.at < 0 {
		return false
	}
	end := index + 1
	if rest {
		end = len(p.order)
	}
	removed := make(map[int]bool)
	for _, i := range p.order[index:end] {
		removed[i] = true
	}
	remap := make([]int, len(p.queue))
	queue := make([]spotify.Track, 0, len(p.queue)-len(removed))
	for i, t := range p.queue {
		if !removed[i] {
			remap[i] = len(queue)
			queue = append(queue, t)
		}
	}
	order := make([]int, 0, len(queue))
	for _, i := range p.order {
		if !removed[i] {
			order = append(order, remap[i])
		}
	}
	p.order, p.queue = order, queue
	p.sync()
	return true
}
