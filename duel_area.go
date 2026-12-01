package main

func (search duelSearch) evaluate(state duelState, releases *[duelCells]int, ourCount, theirCount int) int {
	if search.hazards != nil {
		return search.evaluateRoyale(state, releases, ourCount, theirCount)
	}
	return duelEvaluatePacked(state, releases, ourCount, theirCount)
}

// Expand both snakes' reachable space one layer at a time. A cell is scored
// when either snake first reaches it, with length breaking simultaneous ties.
func duelEvaluatePacked(state duelState, releases *[duelCells]int, ourCount, theirCount int) int {
	// Group cells by the first turn when their last segment has vacated.
	var opensAt [duelCells + duelMaxDepth + 2]boardSquares
	var blocked boardSquares
	for _, snake := range state.snakes {
		for i, cell := range snake.body {
			if turn := len(snake.body) - i; turn > 1 && turn == releases[cell] {
				opensAt[turn].add(cell)
				blocked.add(cell)
			}
		}
	}
	food := state.food
	available := duelBoard.without(blocked)
	var front, visited [2]boardSquares
	var territory, foodDistance [2]int
	for player, snake := range state.snakes {
		front[player].add(snake.body[0])
		visited[player] = front[player]
		territory[player] = 1
		if !front[player].and(food).empty() {
			foodDistance[player] = 1
		}
	}
	lengthDifference := len(state.snakes[0].body) - len(state.snakes[1].body)
	for step := 1; !front[0].empty() || !front[1].empty(); step++ {
		available = available.or(opensAt[step])
		claimed := visited[0].or(visited[1])
		for player, snake := range state.snakes {
			if step <= snake.health {
				front[player] = front[player].adjacent().and(available).without(visited[player])
				visited[player] = visited[player].or(front[player])
			} else {
				front[player] = boardSquares{}
			}
		}
		ourArea, theirArea := front[0].without(claimed), front[1].without(claimed)
		if lengthDifference <= 0 {
			ourArea = ourArea.without(front[1])
		}
		if lengthDifference >= 0 {
			theirArea = theirArea.without(front[0])
		}
		// Routes into cells claimed by an opponent cannot extend past them.
		front = [2]boardSquares{ourArea, theirArea}
		for player, area := range front {
			territory[player] += area.count()
			if foodDistance[player] == 0 && !area.and(food).empty() {
				foodDistance[player] = step + 1
			}
		}
	}
	reach := [2]int{visited[0].count(), visited[1].count()}
	return duelAreaScore(state, territory, reach, foodDistance, ourCount, theirCount)
}
