package main

import "testing"

func duelPosition() moveRequest {
	you := snake{ID: "you", Health: 90, Body: []point{{2, 2}, {2, 1}, {1, 1}}}
	opponent := snake{ID: "opponent", Health: 90, Body: []point{{4, 2}, {4, 1}, {3, 1}}}
	return moveRequest{
		You: you,
		Board: board{
			Width: 11, Height: 11,
			Snakes: []snake{you, opponent},
			Food:   []point{{3, 2}, {7, 8}},
		},
	}
}

func TestTailCells(t *testing.T) {
	request := duelPosition()
	tail := request.You.Body[2]
	position := newPosition(request)
	if !position.survives(position.cell(tail), 90) {
		t.Fatal("the tail should vacate when only one segment occupies it")
	}
	request.You.Body = append(request.You.Body, tail)
	position = newPosition(request)
	if position.survives(position.cell(tail), 90) {
		t.Fatal("a stacked tail should still occupy its cell")
	}
	request.You.Body = request.You.Body[:3]
	request.Game.Ruleset.Name = "constrictor"
	position = newPosition(request)
	if position.survives(position.cell(tail), 90) {
		t.Fatal("the tail should not vacate in Constrictor")
	}
}

func TestCoiledSnakeAndBorders(t *testing.T) {
	request := duelPosition()
	request.You.Body = []point{{0, 0}, {0, 0}, {0, 0}}
	position := newPosition(request)
	head := position.cell(request.You.Body[0])
	if !position.blocked[head] {
		t.Fatal("a coiled body should still occupy the old head cell")
	}
	move := chooseMove(request)
	if move != "up" && move != "right" {
		t.Fatalf("move = %q, want a move inside the board", move)
	}
}

func TestAvoidsEqualLengthHead(t *testing.T) {
	if move := chooseMove(duelPosition()); move == "right" {
		t.Fatal("move enters a contested cell against an equal-length opponent")
	}
}

func TestOnlyFoodPreventsStarvation(t *testing.T) {
	request := duelPosition()
	request.You.Health = 1
	request.Board.Food = []point{{2, 3}}
	if move := chooseMove(request); move != "up" {
		t.Fatalf("move = %q, want up to reach food", move)
	}
}

func TestRoyaleHazards(t *testing.T) {
	request := duelPosition()
	request.Game.Map = "royale"
	request.Board.Hazards = []point{{2, 3}}
	position := newPosition(request)
	cell := position.cell(point{2, 3})
	if got := position.healthAfter(cell, 15); got != 0 {
		t.Fatalf("health = %d, want 0 after hazard damage", got)
	}
	request.Board.Food = append(request.Board.Food, point{2, 3})
	position = newPosition(request)
	if got := position.healthAfter(cell, 1); got != 100 {
		t.Fatalf("health = %d, want 100 after eating in the hazard", got)
	}
}

func TestRoyaleRefugeAccountsForDamageBeforeFood(t *testing.T) {
	p := newPosition(moveRequest{Board: board{
		Width:   3,
		Height:  1,
		Hazards: []point{{0, 0}, {1, 0}},
		Food:    []point{{2, 0}},
	}})
	start := p.cell(point{0, 0})
	if distance, _ := p.royaleRefuge(start, 15); distance != -1 {
		t.Fatalf("refuge distance = %d, want unreachable with 15 health", distance)
	}
	if distance, remaining := p.royaleRefuge(start, 16); distance != 2 || remaining != 100 {
		t.Fatalf("refuge = (%d, %d), want (2, 100) after reaching food", distance, remaining)
	}
}

func TestRoyaleDuelCanEatInAnOtherwiseLethalHazard(t *testing.T) {
	p := newPosition(moveRequest{Board: board{Width: duelSize, Height: duelSize, Hazards: []point{{0, 1}}}})
	search := duelSearch{neighbors: p.neighbor, hazards: p.hazards, hazardDamage: p.hazardDamage}
	start, right, hazard := p.cell(point{0, 0}), p.cell(point{1, 0}), p.cell(point{0, 1})
	var state duelState
	state.snakes[0] = duelSnake{body: []int{start, right, right}, health: 15}
	releases := state.releases()
	if _, count := search.moves(state, &releases, 0, 0); count != 0 {
		t.Fatalf("legal moves = %d, want 0 without food", count)
	}
	state.food[hazard] = true
	options, count := search.moves(state, &releases, 0, 0)
	if count != 1 {
		t.Fatalf("legal moves = %d, want 1 with food in the hazard", count)
	}
	var body [4]int
	next := search.advance(state, 0, options[0], body[:])
	if next.body[0] != hazard || next.health != 100 || len(next.body) != len(body) {
		t.Fatalf("move into food = %+v, want to reach the hazard, heal, and grow", next)
	}
}

func TestSearchPrefersOpenSpaceToClosedPocket(t *testing.T) {
	request := duelPosition()
	request.Board.Width, request.Board.Height = 7, 7
	request.You.Body = []point{{3, 2}, {3, 1}, {2, 1}, {2, 2}, {2, 3}, {2, 4}, {3, 4}, {4, 4}, {4, 3}, {4, 2}, {4, 1}}
	request.Board.Snakes = []snake{request.You}
	request.Board.Food = []point{{3, 3}}
	// On this turn only the pocket is accessible. On the next layout, the
	// tail vacates the square to the right, opening the other half of the board.
	if got := chooseMove(request); got != "up" {
		t.Fatalf("move = %q, want up in the first layout", got)
	}
	request.You.Body = request.You.Body[:10]
	request.Board.Snakes[0] = request.You
	if got := chooseMove(request); got != "right" {
		t.Fatalf("move = %q, want right toward open space", got)
	}
}

func TestConstrictorCannotReturnThroughTheHead(t *testing.T) {
	p := newPosition(moveRequest{Board: board{Width: 5, Height: 1}})
	if got := p.constrictorRouteBound(p.cell(point{2, 0})); got != 3 {
		t.Fatalf("route bound = %d, want 3 squares in one branch", got)
	}
}

func TestBoardNeighborsDoNotWrapAtTheEdge(t *testing.T) {
	for _, tt := range []struct {
		cell int
		want []int
	}{
		{63, []int{52, 62, 64, 74}},
		{65, []int{54, 64, 76}},
		{66, []int{55, 67, 77}},
	} {
		var origin, expected boardSquares
		origin.add(tt.cell)
		for _, neighbor := range tt.want {
			expected.add(neighbor)
		}
		if got := origin.adjacent().and(duelBoard); got != expected {
			t.Errorf("neighbors of %d = %v, want %v", tt.cell, got, expected)
		}
	}
}

func TestConstrictorSimulationRemovesBothBodiesOnTie(t *testing.T) {
	state := constrictorRollout{heads: [4]int{0, 2, 22, -1}, lengths: [4]int{3, 3, 3, 0}}
	for player, head := range state.heads[:3] {
		state.bodies[player].add(head)
	}
	next, alive, _ := state.step([4]int{1, 1, 23, -1})
	occupied := next.occupied()
	if alive != 1 || next.heads[0] != -1 || next.heads[1] != -1 ||
		occupied.count() != 2 || !occupied.has(22) || !occupied.has(23) {
		t.Fatalf("after the tie, got heads %v and occupied cells %v", next.heads, occupied)
	}
}

func TestDuelTurnsAwayBeforeOpponentCutsOffCorridor(t *testing.T) {
	// Turn 64 of the Zilverline.com replay, before the shorter snake was driven to the edge.
	you := snake{ID: "you", Health: 99, Body: []point{{3, 9}, {3, 8}, {3, 7}, {4, 7}, {5, 7}, {6, 7}, {7, 7}}}
	opponent := snake{ID: "opponent", Health: 97, Body: []point{
		{4, 6}, {3, 6}, {3, 5}, {3, 4}, {3, 3}, {3, 2}, {3, 1}, {2, 1}, {1, 1}, {0, 1}, {0, 2}, {1, 2}, {2, 2},
	}}
	request := moveRequest{
		Turn: 64,
		You:  you,
		Board: board{
			Width: 11, Height: 11,
			Snakes: []snake{opponent, you},
			Food:   []point{{9, 7}},
		},
	}
	request.Game.Ruleset.Name = "standard"
	request.Game.Map = "standard"
	if got := chooseMove(request); got != "left" {
		t.Fatalf("move = %q, want left to turn away from the longer snake", got)
	}
}
