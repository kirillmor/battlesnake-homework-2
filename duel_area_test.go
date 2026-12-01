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
			s.food.add(rng.Intn(duelCells))
		}
		releases := s.releases()
		want := search.referenceControlledScore(s, &releases, 3, 2)
		if got := duelEvaluatePacked(s, &releases, 3, 2); got != want {
			t.Fatalf("position %d: packed score %d, original %d", n, got, want)
		}
	}
}

// Cell-by-cell reference implementation used to check the packed expansion.
func (search duelSearch) referenceControlledScore(state duelState, releases *[duelCells]int, ourCount, theirCount int) int {
	var frontier [2][]int
	var visited [2][duelCells]bool
	var territory, reach, foodDistance [2]int
	for player, snake := range state.snakes {
		head := snake.body[0]
		frontier[player] = []int{head}
		visited[player][head] = true
		territory[player], reach[player] = 1, 1
		if state.food.has(head) {
			foodDistance[player] = 1
		}
	}
	difference := len(state.snakes[0].body) - len(state.snakes[1].body)
	for step := 1; len(frontier[0])+len(frontier[1]) > 0; step++ {
		previously := visited
		var claims [2][duelCells]bool
		for player, cells := range frontier {
			if step <= state.snakes[player].health {
				for _, cell := range cells {
					for _, next := range search.neighbors[cell] {
						if next >= 0 && !visited[player][next] && releases[next] <= step {
							visited[player][next] = true
							reach[player]++
							claims[player][next] = !previously[0][next] && !previously[1][next]
						}
					}
				}
			}
			frontier[player] = cells[:0]
		}
		for cell := range duelCells {
			both := claims[0][cell] && claims[1][cell]
			if claims[0][cell] && (!both || difference > 0) {
				frontier[0] = append(frontier[0], cell)
				territory[0]++
				if foodDistance[0] == 0 && state.food.has(cell) {
					foodDistance[0] = step + 1
				}
			}
			if claims[1][cell] && (!both || difference < 0) {
				frontier[1] = append(frontier[1], cell)
				territory[1]++
				if foodDistance[1] == 0 && state.food.has(cell) {
					foodDistance[1] = step + 1
				}
			}
		}
	}
	return duelAreaScore(state, territory, reach, foodDistance, ourCount, theirCount)
}
