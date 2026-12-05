package main

// banner.go — server start hone par (deploy logs / terminal) RAJ DEV ASCII portrait chhapta hai.
// Akshar sirf R A J D E V hain. Colour: terminal (TTY) mein apne-aap, ya BANNER_COLOR=1 se.
// Koyeb logs mein sirf seedha text chahiye to kuch mat karo (default plain); band karne ke liye BANNER=0.

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/jpeg"
	"io"
	"os"
	"strings"
)

const bannerJPEG = "/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAAQDAwQDAwQEBAQFBQQFBwsHBwYGBw4KCggLEA4RERAOEA8SFBoWEhMYEw8QFh8XGBsbHR0dERYgIh8cIhocHRz/2wBDAQUFBQcGBw0HBw0cEhASHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBz/wAARCAB9AGQDASIAAhEBAxEB/8QAHwAAAQUBAQEBAQEAAAAAAAAAAAECAwQFBgcICQoL/8QAtRAAAgEDAwIEAwUFBAQAAAF9AQIDAAQRBRIhMUEGE1FhByJxFDKBkaEII0KxwRVS0fAkM2JyggkKFhcYGRolJicoKSo0NTY3ODk6Q0RFRkdISUpTVFVWV1hZWmNkZWZnaGlqc3R1dnd4eXqDhIWGh4iJipKTlJWWl5iZmqKjpKWmp6ipqrKztLW2t7i5usLDxMXGx8jJytLT1NXW19jZ2uHi4+Tl5ufo6erx8vP09fb3+Pn6/8QAHwEAAwEBAQEBAQEBAQAAAAAAAAECAwQFBgcICQoL/8QAtREAAgECBAQDBAcFBAQAAQJ3AAECAxEEBSExBhJBUQdhcRMiMoEIFEKRobHBCSMzUvAVYnLRChYkNOEl8RcYGRomJygpKjU2Nzg5OkNERUZHSElKU1RVVldYWVpjZGVmZ2hpanN0dXZ3eHl6goOEhYaHiImKkpOUlZaXmJmaoqOkpaanqKmqsrO0tba3uLm6wsPExcbHyMnK0tPU1dbX2Nna4uPk5ebn6Onq8vP09fb3+Pn6/9oADAMBAAIRAxEAPwD6zm8JXmneD7Tw/pKoCy4nldtuc8sfxP6VZ8R+Em1fTNG0tpVS3gZfNI6kBccV51qHxD1HV/ECww3skVpJOqRxRnb8u4Dkjk16VrVhfah4j0traYww2aGWVz05OMY7kgGvneaE1LlT6L5HqtTg1zNdWZaGDQtSttD8PQNHIJl+0bkLAKeScn+dbfiPWp49U03SLKby7i4kBlZQCUT8fWtW4uIbS7s2ijj3XjFGk7nCkj69KytP0J28U32r3eAo+S3UnqMAbv6Vsqco3hB7v7luZc6laclsvvZneKfh9B4mG281K483afJTK7Qe5xjmsfS/g14YhC29wZbm9iUNKd5C8+w6CuD+IP7ROieDPFF7OANTubVHt7e2hkAVWzyzt2HXgZNeIN+1Z4xivrue1urKBbmQyNGLVWHIGBk5OAOBzWtLCqo7xjpfrf7yZ1pQVnI9gHhCOfxg9rp8UjaeLsRhsEhVzzk/nXsPiLw+nijX9P09+NPsYvNmA4yWOFX8h+VfN3gn9qlNFtYbXU/DkNwm8u89nLskYnqSrZGfxFeq+Ev2gfBWvXurm51c6TJeFRB9sQrtAXbywyvB561l9TqQVprdmksSpO8Xsdn4j+FmkaraothYpaXEcijegwGXPOfXjmrV18L/AA6+nPYRaWiuI8rcD7+713ev6VJcePdK02bS7QanFdpIAZbqNlZcEcNkccn0qzqXi7TdEt3Y6rHcS3Mo8tVZW2KSPTsOTzQ1QV394k6ztYzbL4XaFHothb6jYxPLCA0jDjc565I6jmuUk+GGkx/EK3gtISuniH7TJEGOEIJAGeuCcV1Pif4g6fZ6ppVulwsluH824ZDnA6KOPfn8KuweNfC9tqDumoRPNeYLyg5C4HAJ7CokqLfLF2Str3LTrJczvqeUeNUnn8SXqWstw0FuwhXkkDA5A/EmivWtN1Pw9YQNDaTJOu9meUDfuc8kk+vNFcvsI/zpG6rSX2WfL+jamYdes5nbKxzI5x6BgTX0jqfjmDT9QSWIJc2ksWGw2MHPH6GvjiHVXilR0bDKcg1vXXjC9vrdIZJQqL2XvXo06ShqzCpLnZ7V4x+J0P2mG6nuEtLW0+ddrf6v/aJr54+J37TOt+KFm03S7yaz04Ao0iHZLMD64+6D6Dn3rhfi54nkgsrHT42bdcsZZOeqrwB+Zz+FeSLO7Nnv2FdVCin70kc1apb3YmldX8ly5DE4oiY4PfBH8qgiEs2FEe5j2UVqQ6RfMm4Wdycf9MWA6fSvQSscjdxkczLggke1Tf2hKnIc59uKikt57cYmheL/AH1I/nURXPpTsK53/wAPfHl1peopp1xMfsV0dqgniOTsR6A9D+Br27SjfarceXboWYdccAfWvk1gVZSP4T1FfVfwf8Rf2r4B1K6Rv+JpZny5j36fK34jP4g15GZUuSPtYLV6Ht5Q1VqeyqPTc6r/AIRHVJOWlhU/7xoHhDUl6XMP5mtn4XaAfGmszxajd3Jt4IvMKpIQXOQMZ/Gtjxt8LrmysZtV0HUJLzT4wWZPMy6AdcEcMB+dcSwGJlDmTR6DzDAwqeycX/XzOaj07WLRFiRoiB3DkZorhE1m+iyovJwM/wB80VyOnXWl0egqeEkr2f8AXzPPvNI6Cplmz1ODVNCG45qZcDHGa+gcT5DmPMfindr/AG7Yqx3NHbcL7lj/AIVyCXEdnD9qvWKx9UiU/M/49h7103xFijbxMbiQExw2yM/tycL9WOB+Z7V5bqF9LqV20jcqDhQOn4e1dENEYT1ZrXPjTVJMpZP9jg7LCNufqep/E1Xh8Ta5DIHXUrjd7uTVKK1llX5Yzge1Trp9wQB5TZ+lL2jGqZ2Ok/E28XbBqyieI8GQDkfUdDXQzwWeowi6sHCbxkFOVP1FeWy6VcIuXQgU/S9YutCnyjZhJ+aMng1cKl9yZQsdlLK0BInHlerD7v4+le2fs2auy+N7jSSwa21ayliI7FkG9T9eGH4141b6lba1bNJbhzIqFnjCksqgc9OorR+FvjA+DviJ4e1LAaxe5UoVGNgIKsp/A5oqWlFo0w8vZ1Iyeh95eAtUs/Anim7F+zRWlzFsWTBIU7geat+MvinZWumXGj+F7MR28wYSXBXGd3UqvqfU1yutfE2wuIUaC3SaUdicf0rm5fiQ46aZF/33/wDWry6uNrQ9yEPxPco5VhqrVWdT8Dn0066my628rAnqEJFFacvxL1Df+7tLZV9CSaK81vEt35V957cVhIq3N+f+R5Yo5yOKkUgEDNRKeAO9SAjj2r32fFJnkvxailj1K3ADCC7QMX7Fk+UD8A2fxriNe0GTRNUjsoQZ28tWIUcqT2New/E2zfUNASCCCSS4D+cpXsFGCMeuD+lZHi7Sbi8S2u7YKjXNrFIZcZPKDp+NZuqlJI0VFtXZ59Y3l3p8kcc1rHEp/v8AWvRNMji1W2xBErSY5KrnbWDp3hFpEuDL58ySKdqEHEZ9dxxnHPFeo/Bjwi0upXUR3DKjAHp3rOvNJXR0YanJvlZ4v4h0+R7lkaWVSP4EqhpmhaVcTmK5mnDLncM9ORnPHHJA5xX03q3wkN/qLGBo1fzC6FgMgitTwr8H5Uu5WvfJZpmzJst/mk+pJNTDErk3HPCPm2Oa+GHhLT9KsnmtFEkMwGC4+ZcjkGvLfD3hE6h8SP7ELSx2UF5JLiKPcyqjbgFHqSAB9a+w9S8Ow6RZeVDGi7RkqqgY/KvMvCEGp6J4o8R6zplvay2xuUiuQ6gyBXReUz05PP1rCFdwc35G88PGfJFbXM6afDM6RzxAlh5c4AdCDgg44/8A11CbktyTjFdT4s0a9uL3NlYzSo7GR2QcBiApH/jtYB8M62ykf2VcfkP8a7KFGpOmpOLObEYmFOo4Rl+JnPMxbg8fWirTeGtcB/5BVx+lFbfVp/ysw+tw/mRlYwvJ/KnhgoHApoBqG5ZkWk2ZIdebJmjfPMeRj2PWpfC6xXtnZW80aE2X7ht/s23Fc9PfyRvx2pE1SC2v5I7aTh0SVeejYww/Aj9a4q0Lu6O+hU0UZHrOsaTp1hpr3PylgPlAHes/4Y+I9A8P688c99DKwXc4VhxnHB9Mc15z4k+IEemWsK3jFmOSkQ/iPrXBaeDrfiAyzeTYWkh3vIyHA+pAzk0qdFzV3obVK8Yy5Vqz68ufiB4Tv/EJ0yyurhtUkcrBHHAzKT6FgNo/Ot/RvFkVhfNaXsAjuU5GRgOP7wr5d0u/8TeGrlI9O1NLlUfO+3UuNnPBHX9Oa04PjLqGo+IYLHXLUtbeaIkuBAyFSTjcp6/UU3h2leLF9Z+zNH0L4p8Qx3jSGIggqTxXE/DEy3sfieQuqRfbR+83D5NqLz09sjPFZGvagLdjapJwqF3cHqAKq+BPC9xqPhjUdc+y3ktnPdyRu9qSRhAB8yjnGarBYT6zJxcrX6syxmMjhUptXSKWo/EHxHFeTPbXKQ2bSkRIedq9vrWZP8ZPEELvH9rDMp7KKs+KtL0+ezhXTIpjOJATuPAFeY3dvKlzMrRsCGORivrKlNUrRhsj4+lVp125c6kzu5fjPr+/i4J/AUV5y0Dk/cb8qKy5pHR7OJ1OheOdP1m5W1STbPjoe9dNdD5CTya8g8KeE7vTtWhubiM/L0K16rLcZUg14crLY9mN+phXnD/WsG4srmeSa6toZZTaK0kgjUsUi/ic47Dg12Wl+HdT8VaolhpNq1xcNknBwqjuWY8AV7Vo/hey+G2g3FlNJDc6hfZN9ccBNmOYhnnbj8yamna7v1KqXsrHyxDptp4pubSe/mbZCpjIXGG78Gur0690zwM4uI9PjngPBR4UlH/j4OK8lXVbi1lvEtECW0M5fywf9Wu44H07V6Ho/wAQrKSFBLaQyOSAWcdPXipdOa21RtTrxWuzPUvCnxak1+6+w2mktFbzn5lTCRrj1CqOPauw8Vtp09hay39tCr27B0kdMbcdx6CvKLL4y2nh+6uIdPt7eK12BVCqMbuDnp/nNcl44+L954mszZNJv3gAuo4H/wCviodCc5X2RpLFxS1d2afjLxFNFcvYwO1xeXb/ACBOdxJGAPrgV6T8EPiNd+CvGUngXUbhTZkq0UjA/u52jDMuR/CST64I9687+FXhqWa7/wCEg1Y5miXEIk6IMfe+vX6Vy8/iqOX4pDXLFyIxfRCKQdwCEDfzP0rWhbmcI7I566bgpy3Z9bfGv4bPfaK3ifw2Gt720G+9s7cfLMo6uoH8Q64HUV8sy3kzMzF8knJNfoJ4bvPtVjDMCuWjVmMZyjP3IP0rzz4o/s/aR4ttp9U8PRR6drhBcxoNsN03XBHRSfUfiK9GjiGlyyPKlhYJuVOKVz42N3Nn7/6UVs3nhiWyupra6lEFzCxSSKQYZGHBBFFd3Kzl54kvheW7udOV7vAl9q6fSPD154g1GGxtFHmynlj0RR1Y+gAqz4G+D/iLVjYagZRpulSKDI9yp3uP9hOpz68Cve7Dwrpnha1kjsY33MAJ55Gy8pH8I7AdyBXg2ue5zJbB4M0nTfCVibPT0Y/L5s07/emI4DH09gOAK878datIZ5p0kCSENsdwSsQAO5z9P516HEXa3vZDncwAryb4hwk2NwSu7AOBjO4j5gAPTIyT2qorUzk9D5HvtR8jXLu8hUtFJIyyRv8AxAnkH69anfT7e9Hn2E+2NhjY3VT6Gsa4mMt1dPgfNK386gSRoX3xuyN6g1s49UZqVtGbcHh27uJxEOd38WePrXo/hfwXptiv2q+nRjHyZJCAqAfpXmtn4lvbNSEuBhuuVBpt74gutRVVuLiSVV+6pPyj/gI4rKVOpPRuyN41KcNUrs9I8b/EaO9tG0fQ90Wn8rNOPlM4/ur6L6nv9K4zw4n2rX9Gtwjnzb2FcIOT846flWFGS53P+Vdt8KrCTVPiR4bgjJBW487htp+UE8VtCnGnG0TGpUlUd5H6R+GFZbK2HBDp5m9ej54B9unNdVGcKKxdBt2hs4kOMAZBHQ5OT9Oa3QhCdKzA888VfCbQvFesSand2cJuZFCuxU5YjjP5Yor0HaW5BK+oorVV5pWTM3Ri3do4aPzJpGk4WJeFwOT7/hUN3Y+eg2rlQDj/AD61oXpW0WNUX5dmQM1HbX3lNgRggjdyaxsjS5z81mY1dNvOea8x+JOnL/ZNySiNiNgFzyWI+np2r3O6jS5XJUKSMnFcXr+kQ35RJjlGbYBjgDGTQtxvY/NOe3mt7u5jnQrKsh3KexzUTAN35r1X456Pa6V8StTt7ZSqSRxTH/eI5x7cCvM3jQMFZd2fwroSMiqLYtU8UCx8kgH3q0ljCwyN446bqc1tbwDd5ZY/7TUWC41Dv+4N38q9Y/Z2sLlviZbXxi3WsETpJKVBVC2AoGeM/rXmiAeUWAAUD7or7T+BPgKwh8FeHoy5MmpoL+aUKFYllyF+gAwKJaIFufTGnACEE4Oe4BGRjPStHII5rkU1L+ybe2gEbTKVIBdzwBnj9KWHxK8txZqbdcXcTS/e+5gZx05rnujWzOqK8/8A16KyTqZXH7tueThyKKAsf//Z"

// renderBanner: cols chaudai ka portrait. color=true to ANSI 24-bit rang.
func renderBanner(cols int, color bool) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(bannerJPEG)
	if err != nil {
		return "", err
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	b := img.Bounds()
	if cols < 20 {
		cols = 20
	}
	rows := cols * b.Dy() / b.Dx() / 2 // terminal ke akshar lambe hote hain
	up, lo := "RAJDEV", "rajdev"
	var sb strings.Builder
	k := 0
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			// is cell ka average rang
			x0, x1 := b.Min.X+x*b.Dx()/cols, b.Min.X+(x+1)*b.Dx()/cols
			y0, y1 := b.Min.Y+y*b.Dy()/rows, b.Min.Y+(y+1)*b.Dy()/rows
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if y1 <= y0 {
				y1 = y0 + 1
			}
			var r, g, bl, n uint32
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					cr, cg, cb, _ := img.At(xx, yy).RGBA()
					r, g, bl, n = r+cr>>8, g+cg>>8, bl+cb>>8, n+1
				}
			}
			r, g, bl = r/n, g/n, bl/n
			l := (0.3*float64(r) + 0.59*float64(g) + 0.11*float64(bl)) / 255
			L := (l - 0.02) / 0.42
			cut, hi := 0.08, 0.45
			if !color { // rang nahi hai to akshar ka case aur khaali jagah hi shakal banate hain
				cut, hi = 0.30, 0.62
			}
			if L < cut {
				sb.WriteByte(' ')
				k++
				continue
			}
			var ch byte
			if L > hi {
				ch = up[k%6]
			} else {
				ch = lo[k%6]
			}
			k++
			if color {
				m := r
				if g > m {
					m = g
				}
				if bl > m {
					m = bl
				}
				if m == 0 {
					m = 1
				}
				boost := 175 / float64(m)
				if boost > 2.4 {
					boost = 2.4
				}
				c := func(v uint32) int {
					x := int(float64(v) * boost)
					if x > 255 {
						x = 255
					}
					return x
				}
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm%c", c(r), c(g), c(bl), ch)
			} else {
				sb.WriteByte(ch)
			}
		}
		if color {
			sb.WriteString("\x1b[0m")
		}
		sb.WriteByte('\n')
	}
	return sb.String(), nil
}

// printBanner: start par ek baar. BANNER=0 se band, BANNER_COLOR=1/0 se rang zabardasti.
func printBanner(w io.Writer) {
	if os.Getenv("BANNER") == "0" {
		return
	}
	color := false
	if f, ok := w.(*os.File); ok {
		if st, err := f.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
			color = true
		}
	}
	switch os.Getenv("BANNER_COLOR") {
	case "1":
		color = true
	case "0":
		color = false
	}
	art, err := renderBanner(64, color)
	if err != nil {
		return
	}
	fmt.Fprint(w, "\n"+art)
	fmt.Fprintln(w, "  ASTRATOONIX  —  built by RAJ DEV  ·  t.me/raj_dev_01  ·  github.com/rajdev1009")
	fmt.Fprintln(w)
}
