// negotiate.go - Accept header content negotiation (RFC 9110, section 12).
//
// Copyright (c) 2026, Caltech
// All rights not granted herein are expressly reserved by Caltech
//
// Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:
//
// 1. Redistributions of source code must retain the above copyright notice, this list of conditions and the following disclaimer.
//
// 2. Redistributions in binary form must reproduce the above copyright notice, this list of conditions and the following disclaimer in the documentation and/or other materials provided with the distribution.
//
// 3. Neither the name of the copyright holder nor the names of its contributors may be used to endorse or promote products derived from this software without specific prior written permission.
//
// THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
package main

import (
	"strconv"
	"strings"
)

// acceptRange is one media range of an Accept header.
type acceptRange struct {
	typ, sub string  // lower case; "*" is a wildcard
	q        float64 // 0 to 1
}

// parseAccept reads the media ranges of an Accept header value. A range that
// is not well formed (no type/subtype, or a q that is not a number from 0 to
// 1) is ignored, the rest are kept.
func parseAccept(header string) []acceptRange {
	var ranges []acceptRange
	for _, item := range strings.Split(header, ",") {
		parts := strings.Split(item, ";")
		media := strings.ToLower(strings.TrimSpace(parts[0]))
		slash := strings.Index(media, "/")
		if slash <= 0 || slash == len(media)-1 || strings.Count(media, "/") != 1 {
			continue
		}
		r := acceptRange{typ: media[:slash], sub: media[slash+1:], q: 1}
		if r.typ == "*" && r.sub != "*" {
			continue // "*/html" is not a range
		}
		valid := true
		for _, param := range parts[1:] {
			name, value, found := strings.Cut(param, "=")
			if !found || strings.ToLower(strings.TrimSpace(name)) != "q" {
				continue
			}
			q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || q < 0 || q > 1 {
				valid = false
				break
			}
			r.q = q
		}
		if valid {
			ranges = append(ranges, r)
		}
	}
	return ranges
}

// negotiate picks the offer an Accept header prefers. Each offer gets the q
// of the most specific range that matches it (type/subtype, then type/*, then
// */*); the offer with the highest q above zero wins and a tie goes to the
// earlier offer, so offers are in the server's order of preference. An absent
// or empty header accepts anything and gets the first offer. A header with no
// usable range, or none that matches, accepts nothing (ok is false: 406).
func negotiate(accept string, offers []string) (string, bool) {
	if strings.TrimSpace(accept) == "" {
		if len(offers) == 0 {
			return "", false
		}
		return offers[0], true
	}
	ranges := parseAccept(accept)
	best, bestQ := "", 0.0
	for _, offer := range offers {
		typ, sub, _ := strings.Cut(strings.ToLower(offer), "/")
		q, specificity := 0.0, 0
		for _, r := range ranges {
			s := 0
			switch {
			case r.typ == typ && r.sub == sub:
				s = 3
			case r.typ == typ && r.sub == "*":
				s = 2
			case r.typ == "*":
				s = 1
			}
			if s > specificity || (s == specificity && s > 0 && r.q > q) {
				specificity, q = s, r.q
			}
		}
		if q > bestQ {
			best, bestQ = offer, q
		}
	}
	return best, bestQ > 0
}
