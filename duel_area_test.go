package main

import (
	"math/rand"
	"testing"
)

func TestPackedScoreMatchesReference(t *testing.T) {
	p := newPosition(moveRequest{Board: board{Width: duelSize, Height: duelSize}})
	search := duelSearch{neighbors: p.neighbor}
	rng := rand.New(rand.NewSource(291129))
	for n := 0; n < 12000; n++ {
		var s duelState
		for i := range s.snakes {
			length := 1 + rng.Intn(55)
			b := make([]int, length)
			for j := range b {
				b[j] = rng.Intn(duelCells)
			}
			s.snakes[i] = duelSnake{body: b, health: rng.Intn(101)}
		}
		if s.snakes[0].body[0] == s.snakes[1].body[0] {
			continue
		}
		for i := 0; i < rng.Intn(8); i++ {
			s.food[rng.Intn(duelCells)] = true
		}
		releases := s.releases()
		ourDistance := search.referenceArrivals(s.snakes[0], &releases)
		theirDistance := search.referenceArrivals(s.snakes[1], &releases)
		want := duelScoreFromArrivals(s, &ourDistance, &theirDistance, 3, 2)
		if got := duelEvaluatePacked(s, &releases, 3, 2); got != want {
			t.Fatalf("position %d: packed score %d, original %d", n, got, want)
		}
	}
}

func (search duelSearch) referenceArrivals(snake duelSnake, releases *[duelCells]int) [duelCells]int {
	// Distances are offset by one so zero means the cell is still unreachable.
	var distance, queue [duelCells]int
	head := snake.body[0]
	queue[0], distance[head] = head, 1
	count := 1
	for front := 0; front < count; front++ {
		cell := queue[front]
		step := distance[cell]
		if step > snake.health {
			continue
		}
		for _, next := range search.neighbors[cell] {
			if next >= 0 && distance[next] == 0 && releases[next] <= step {
				distance[next] = step + 1
				queue[count] = next
				count++
			}
		}
	}
	return distance
}
