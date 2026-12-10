package main

import "sort"

const tick = 10_000_000 // ETW timestamps: 100 ns units

// frameStats computes FPS, average frametime and 1% low from present timestamps.
func frameStats(ts []int64, now int64) (fps, avgMs, low1 float64, ok bool) {
	if len(ts) < 3 {
		return
	}
	s := append([]int64(nil), ts...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	last := s[len(s)-1]
	if now-last > 25*tick/10 { // no present for 2.5 s: app not rendering
		return
	}
	var sum1 int64
	n1 := 0
	var iv []float64
	for i := len(s) - 1; i > 0; i-- {
		if s[i] < last-10*tick {
			break
		}
		d := s[i] - s[i-1]
		if d <= 0 {
			continue
		}
		iv = append(iv, float64(d)/1e4)
		if s[i-1] >= last-tick {
			sum1 += d
			n1++
		}
	}
	if n1 == 0 {
		return
	}
	avgMs = float64(sum1) / float64(n1) / 1e4
	fps = 1000 / avgMs
	sort.Sort(sort.Reverse(sort.Float64Slice(iv)))
	k := len(iv) / 100
	if k < 1 {
		k = 1
	}
	var w float64
	for _, v := range iv[:k] {
		w += v
	}
	low1 = 1000 / (w / float64(k))
	return fps, avgMs, low1, true
}

// pingStats: samples in ms, -1 = lost packet.
func pingStats(samples []float64) (last, avg, jitter, loss float64, ok bool) {
	if len(samples) == 0 {
		return
	}
	var sum, jsum, prev float64
	n, jn, lost := 0, 0, 0
	for _, v := range samples {
		if v < 0 {
			lost++
			continue
		}
		if n > 0 {
			d := v - prev
			if d < 0 {
				d = -d
			}
			jsum += d
			jn++
		}
		sum += v
		prev = v
		n++
	}
	loss = float64(lost) * 100 / float64(len(samples))
	last = samples[len(samples)-1]
	if n == 0 {
		return last, 0, 0, loss, true
	}
	avg = sum / float64(n)
	if jn > 0 {
		jitter = jsum / float64(jn)
	}
	return last, avg, jitter, loss, true
}
