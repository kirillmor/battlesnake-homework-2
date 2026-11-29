package main

import "time"

// Every survivor grows at the same rate, so relative lengths stay constant.
type constrictorRollout struct {
	heads, lengths [4]int
	bodies         [4]boardSquares
}

func (s constrictorRollout) occupied() (occupied boardSquares) {
	for _, body := range s.bodies {
		occupied = occupied.or(body)
	}
	return occupied
}

func (s constrictorRollout) step(moves [4]int) (constrictorRollout, int, int) {
	// All moves are chosen before resolving collisions or removing bodies.
	alive, opponentsEliminated := 0, 0
	for player, target := range moves {
		if s.heads[player] < 0 {
			continue
		}
		survives := target >= 0
		for rival, opposing := range moves {
			if rival != player && target == opposing && s.lengths[rival] >= s.lengths[player] {
				survives = false
			}
		}
		if !survives {
			s.heads[player], s.bodies[player] = -1, boardSquares{}
			if player != 0 {
				opponentsEliminated++
			}
		} else {
			s.heads[player] = target
			s.bodies[player].add(target)
			alive++
		}
	}
	return s, alive, opponentsEliminated
}

type constrictorRandom uint64

func (r *constrictorRandom) next() int {
	x := uint64(*r)
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	*r = constrictorRandom(x)
	return int(x % 17)
}

func constrictorConnected(start int, available boardSquares) int {
	var frontier boardSquares
	frontier.add(start)
	seen := frontier
	for !frontier.empty() {
		frontier = frontier.adjacent().and(available).without(seen)
		seen = seen.or(frontier)
	}
	return seen.count()
}

// Alternate between two local policies to sample different replies.
func (p position) rolloutConstrictor(s constrictorRollout, first, sample int, seed constrictorRandom) int {
	for turn := 0; turn < duelCells; turn++ {
		available := duelBoard.without(s.occupied())
		var choices [4]boardSquares
		for player, head := range s.heads {
			if head >= 0 {
				var origin boardSquares
				origin.add(head)
				choices[player] = origin.adjacent().and(available)
			}
		}
		moves := [4]int{-1, -1, -1, -1}
		for player, head := range s.heads {
			if head < 0 {
				continue
			}
			if player == 0 && turn == 0 {
				moves[player] = first
				continue
			}
			best := -10000
			for _, next := range p.neighbor[head] {
				if next < 0 || !choices[player].has(next) {
					continue
				}
				var target boardSquares
				target.add(next)
				exits := target.adjacent().and(available).count()
				score := 4*constrictorConnected(next, available) + seed.next()
				if (sample+player)%3 == 0 {
					score -= 4 * exits
				} else {
					score += 4 * exits
				}
				if exits == 0 {
					score -= 45
				}
				for rival, candidates := range choices {
					if rival != player && s.lengths[rival] >= s.lengths[player] && candidates.has(next) {
						score -= 100
						break
					}
				}
				if score > best {
					best, moves[player] = score, next
				}
			}
		}
		next, alive, simultaneous := s.step(moves)
		if next.heads[0] < 0 {
			return -4*alive - simultaneous
		}
		if alive == 1 {
			return 12
		}
		s = next
	}
	return 0
}

func chooseConstrictorRollout(request moveRequest, p position, o opponentMap, fallback string) string {
	if !p.constrictor || p.width != duelSize || p.height != duelSize || len(request.Board.Snakes) < 2 || len(request.Board.Snakes) > 4 {
		return fallback
	}
	s := constrictorRollout{heads: [4]int{-1, -1, -1, -1}}
	next := 1
	for _, snake := range request.Board.Snakes {
		player := 0
		if snake.ID == request.You.ID {
			snake = request.You
		} else {
			if next >= len(s.heads) {
				return fallback
			}
			player, next = next, next+1
		}
		if len(snake.Body) == 0 {
			return fallback
		}
		head := p.cell(snake.Body[0])
		if head < 0 {
			return fallback
		}
		s.heads[player], s.lengths[player] = head, len(snake.Body)
		for _, point := range snake.Body {
			if cell := p.cell(point); cell >= 0 {
				s.bodies[player].add(cell)
			}
		}
	}
	if s.heads[0] < 0 {
		return fallback
	}
	var candidates [4]int
	count, best := 0, -1
	for direction, cell := range p.neighbor[s.heads[0]] {
		if cell >= 0 && !p.blocked[cell] && !o.danger[cell] {
			candidates[count] = direction
			count++
			if directions[direction].name == fallback {
				best = direction
			}
		}
	}
	if count < 2 || best < 0 {
		return fallback
	}
	// Each sample gives every candidate the same starting random seed.
	var total [4]int
	deadline := time.Now().Add(12 * time.Millisecond)
	for sample := 0; sample < 20; sample++ {
		seed := constrictorRandom(uint64(request.Turn+1)*87143 + uint64(sample+1)*174343 + uint64(s.heads[0]))
		for _, direction := range candidates[:count] {
			total[direction] += p.rolloutConstrictor(s, p.neighbor[s.heads[0]][direction], sample, seed)
		}
		if sample >= 3 && time.Now().After(deadline) {
			break
		}
	}
	for _, direction := range candidates[:count] {
		if total[direction] > total[best]+3 {
			best = direction
		}
	}
	return directions[best].name
}
