package main

import "time"

const (
	duelSize         = 11
	duelCells        = duelSize * duelSize
	duelInitialDepth = 2
	duelMaxDepth     = 6
	duelWin          = 10_000
	duelTimeBudget   = 30 * time.Millisecond
)

type duelSnake struct {
	body   []int
	health int
}

type duelState struct {
	snakes [2]duelSnake
	food   [duelCells]bool
}

type duelSearch struct {
	neighbors    [][4]int
	deadline     time.Time
	hazards      []int
	hazardDamage int
}

func chooseDuelMove(request moveRequest, position position, opponents opponentMap, fallback string) string {
	mode := request.Game.Ruleset.Name
	gameMap := request.Game.Map
	standard := len(request.Board.Hazards) == 0 &&
		(mode == "" || mode == "standard") && (gameMap == "" || gameMap == "standard")
	if position.width != duelSize || position.height != duelSize ||
		len(request.Board.Snakes) != 2 || (!standard && !position.royale) {
		return fallback
	}

	state := duelState{}
	copy(state.food[:], position.food)
	for _, participant := range request.Board.Snakes {
		index := 1
		if participant.ID == request.You.ID {
			index = 0
			participant = request.You
		}
		if len(participant.Body) == 0 || len(participant.Body) > duelCells+1 {
			return fallback
		}
		body := make([]int, len(participant.Body))
		for i, coordinate := range participant.Body {
			body[i] = position.cell(coordinate)
			if body[i] < 0 {
				return fallback
			}
		}
		state.snakes[index] = duelSnake{body: body, health: participant.Health}
	}
	if len(state.snakes[0].body) == 0 || len(state.snakes[1].body) == 0 {
		return fallback
	}

	preferred := 0
	for i, direction := range directions {
		if direction.name == fallback {
			preferred = i
			break
		}
	}
	search := duelSearch{neighbors: position.neighbor, deadline: time.Now().Add(duelTimeBudget)}
	maxDepth := duelMaxDepth
	if position.royale {
		search.hazards, search.hazardDamage = position.hazards, position.hazardDamage
		maxDepth = 4
	}
	var avoid []bool
	target := position.neighbor[state.snakes[0].body[0]][preferred]
	if position.survives(target, request.You.Health) && !opponents.danger[target] {
		avoid = opponents.danger
	}
	for depth := duelInitialDepth; depth <= maxDepth; depth++ {
		_, move, complete := search.best(state, depth, preferred, avoid, -2*duelWin, 2*duelWin)
		if !complete || move < 0 {
			break
		}
		preferred = move
	}
	return directions[preferred].name
}

func (state duelState) releases() [duelCells]int {
	// The final segment vacates after one turn unless another segment shares its cell.
	var turns [duelCells]int
	for _, snake := range state.snakes {
		for i, cell := range snake.body {
			turns[cell] = max(turns[cell], len(snake.body)-i)
		}
	}
	return turns
}

func (search duelSearch) moves(state duelState, releases *[duelCells]int, player, preferred int) (options [4]int, count int) {
	snake := state.snakes[player]
	neighbors := search.neighbors[snake.body[0]]
	for offset := range directions {
		direction := (preferred + offset) % len(directions)
		cell := neighbors[direction]
		if cell < 0 || releases[cell] > 1 || (snake.health <= search.moveCost(cell) && !state.food[cell]) {
			continue
		}
		options[count] = direction
		count++
	}
	return options, count
}

func (search duelSearch) advance(state duelState, player, direction int, body []int) duelSnake {
	snake := state.snakes[player]
	cell := search.neighbors[snake.body[0]][direction]
	length, health := len(snake.body), snake.health-search.moveCost(cell)
	body[0] = cell
	copy(body[1:length], snake.body[:length-1])
	if state.food[cell] {
		body[length] = body[length-1]
		length++
		health = 100
	}
	return duelSnake{body: body[:length], health: health}
}

func (search duelSearch) best(state duelState, depth, preferred int, avoid []bool, alpha, beta int) (score, move int, complete bool) {
	if time.Now().After(search.deadline) {
		return 0, -1, false
	}
	releases := state.releases()
	ourMoves, ourCount := search.moves(state, &releases, 0, preferred)
	theirMoves, theirCount := search.moves(state, &releases, 1, 0)
	switch {
	case ourCount == 0 && theirCount == 0:
		return 0, -1, true
	case ourCount == 0:
		return -duelWin - depth, -1, true
	case theirCount == 0:
		return duelWin + depth, ourMoves[0], true
	}
	if depth == 0 {
		return search.evaluate(state, &releases, ourCount, theirCount), -1, true
	}

	bestScore, bestMove := -2*duelWin, -1
	// A child only borrows these buffers while it is being evaluated.
	var ourBody, theirBody [duelCells + duelMaxDepth + 2]int
	for _, direction := range ourMoves[:ourCount] {
		ourCell := search.neighbors[state.snakes[0].body[0]][direction]
		if avoid != nil && avoid[ourCell] {
			continue
		}
		ours := search.advance(state, 0, direction, ourBody[:])
		worst := 2 * duelWin
		for _, reply := range theirMoves[:theirCount] {
			theirs := search.advance(state, 1, reply, theirBody[:])
			outcome, finished := search.reply(state, ours, theirs, depth, max(alpha, bestScore), min(beta, worst))
			if !finished {
				return 0, -1, false
			}
			worst = min(worst, outcome)
			if worst <= max(alpha, bestScore) {
				break
			}
		}
		if worst > bestScore {
			bestScore, bestMove = worst, direction
		}
		if bestScore >= beta {
			break
		}
	}
	return bestScore, bestMove, true
}

func (search duelSearch) reply(state duelState, ours, theirs duelSnake, depth, alpha, beta int) (int, bool) {
	ourHead, theirHead := ours.body[0], theirs.body[0]
	if ourHead == theirHead {
		switch {
		case len(ours.body) > len(theirs.body):
			return duelWin + depth, true
		case len(ours.body) < len(theirs.body):
			return -duelWin - depth, true
		default:
			return 0, true
		}
	}
	// Project only food already on the board. Future spawn positions are unknown.
	state.food[ourHead], state.food[theirHead] = false, false
	state.snakes = [2]duelSnake{ours, theirs}
	score, _, complete := search.best(state, depth-1, 0, nil, alpha, beta)
	return score, complete
}

func (search duelSearch) arrivals(snake duelSnake, releases *[duelCells]int) [duelCells]int {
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

func (search duelSearch) evaluate(state duelState, releases *[duelCells]int, ourCount, theirCount int) int {
	ours, theirs := state.snakes[0], state.snakes[1]
	var ourDistance, theirDistance [duelCells]int
	if search.hazards == nil {
		ourDistance, theirDistance = search.arrivals(ours, releases), search.arrivals(theirs, releases)
	} else {
		ourDistance, theirDistance = search.royaleArrivals(ours, &state.food, releases), search.royaleArrivals(theirs, &state.food, releases)
	}
	lengthDifference := len(ours.body) - len(theirs.body)
	var territory, reach, foodDistance [2]int
	for cell, us := range ourDistance {
		them := theirDistance[cell]
		if us > 0 {
			reach[0]++
		}
		if them > 0 {
			reach[1]++
		}
		owner := -1
		switch {
		case us > 0 && (them == 0 || us < them || (us == them && lengthDifference > 0)):
			owner = 0
		case them > 0 && (us == 0 || them < us || (us == them && lengthDifference < 0)):
			owner = 1
		}
		if owner >= 0 {
			territory[owner]++
			if state.food[cell] {
				distance := us
				if owner == 1 {
					distance = them
				}
				if foodDistance[owner] == 0 || distance < foodDistance[owner] {
					foodDistance[owner] = distance
				}
			}
		}
	}

	score := 2*(territory[0]-territory[1]) + 13*max(-8, min(8, lengthDifference))
	score += 4*(ourCount-theirCount) + (ours.health-theirs.health)/8
	for player, snake := range state.snakes {
		room := reach[player] - len(snake.body)
		value := 5 * min(0, room-3)
		hunger := max(0, 55-snake.health)
		if foodDistance[player] > 0 {
			value += (45 + 2*hunger) / foodDistance[player]
		} else {
			value -= hunger
		}
		if player == 0 {
			score += value
		} else {
			score -= value
		}
	}
	return score
}

func (search duelSearch) moveCost(cell int) int {
	if search.hazards == nil {
		return 1
	}
	return 1 + search.hazards[cell]*search.hazardDamage
}

// Track whether the shortest route can be paid for with the snake's health.
func (search duelSearch) royaleArrivals(snake duelSnake, food *[duelCells]bool, releases *[duelCells]int) [duelCells]int {
	var distance, health, queue [duelCells]int
	head := snake.body[0]
	queue[0], distance[head], health[head] = head, 1, snake.health
	count := 1
	for front := 0; front < count; front++ {
		cell := queue[front]
		step := distance[cell]
		for _, next := range search.neighbors[cell] {
			if next < 0 || distance[next] != 0 || releases[next] > step {
				continue
			}
			remaining := health[cell] - search.moveCost(next)
			if food[next] {
				remaining = 100
			}
			if remaining <= 0 {
				continue
			}
			distance[next], health[next] = step+1, remaining
			queue[count] = next
			count++
		}
	}
	return distance
}
