package main

import (
	"math"
	"strings"
)

type point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type snake struct {
	ID     string  `json:"id"`
	Health int     `json:"health"`
	Body   []point `json:"body"`
}

type board struct {
	Width   int     `json:"width"`
	Height  int     `json:"height"`
	Food    []point `json:"food"`
	Hazards []point `json:"hazards"`
	Snakes  []snake `json:"snakes"`
}

type ruleset struct {
	Name     string `json:"name"`
	Settings struct {
		HazardDamagePerTurn *int `json:"hazardDamagePerTurn"`
	} `json:"settings"`
}

type moveRequest struct {
	Game struct {
		Ruleset ruleset `json:"ruleset"`
		Map     string  `json:"map"`
	} `json:"game"`
	Turn  int   `json:"turn"`
	Board board `json:"board"`
	You   snake `json:"you"`
}

type moveResponse struct {
	Move string `json:"move"`
}

type direction struct {
	name   string
	dx, dy int
}

var directions = [...]direction{
	{name: "up", dy: 1},
	{name: "left", dx: -1},
	{name: "down", dy: -1},
	{name: "right", dx: 1},
}

type position struct {
	width, height       int
	constrictor, royale bool
	standardGroup       bool
	hazardDamage        int
	blocked             []bool
	food                []bool
	hazards             []int
	neighbor            [][4]int
}

func (request moveRequest) valid() bool {
	b := request.Board
	return b.Width > 0 && b.Width <= 25 && b.Height > 0 && b.Height <= 25 &&
		request.You.ID != "" && len(request.You.Body) > 0 && b.contains(request.You.Body[0])
}

func (b board) contains(p point) bool {
	return p.X >= 0 && p.X < b.Width && p.Y >= 0 && p.Y < b.Height
}

func newPosition(request moveRequest) position {
	b := request.Board
	size := b.Width * b.Height
	mode := strings.ToLower(request.Game.Ruleset.Name)
	gameMap := strings.ToLower(request.Game.Map)
	standardGroup := len(b.Snakes) > 2 &&
		(mode == "" || mode == "standard") && (gameMap == "" || gameMap == "standard")
	p := position{
		width:         b.Width,
		height:        b.Height,
		constrictor:   mode == "constrictor" || gameMap == "constrictor",
		royale:        mode == "royale" || gameMap == "royale",
		standardGroup: standardGroup,
		blocked:       make([]bool, size),
		food:          make([]bool, size),
		hazards:       make([]int, size),
		neighbor:      make([][4]int, size),
	}
	p.hazardDamage = 14
	if damage := request.Game.Ruleset.Settings.HazardDamagePerTurn; damage != nil {
		p.hazardDamage = max(0, min(*damage, 100))
	}
	for i := range p.neighbor {
		x, y := i%b.Width, i/b.Width
		for d, move := range directions {
			p.neighbor[i][d] = p.cell(point{X: x + move.dx, Y: y + move.dy})
		}
	}
	for _, food := range b.Food {
		if cell := p.cell(food); cell >= 0 {
			p.food[cell] = true
		}
	}
	for _, hazard := range b.Hazards {
		if cell := p.cell(hazard); cell >= 0 {
			p.hazards[cell]++
		}
	}
	p.markBody(request.You.Body)
	for _, other := range b.Snakes {
		if other.ID != request.You.ID {
			p.markBody(other.Body)
		}
	}
	return p
}

func (p position) cell(q point) int {
	if q.X < 0 || q.X >= p.width || q.Y < 0 || q.Y >= p.height {
		return -1
	}
	return q.Y*p.width + q.X
}

func (p position) markBody(body []point) {
	count := len(body)
	if count > 0 && !p.constrictor {
		// Dropping one segment leaves an overlapped tail blocked.
		count--
	}
	for _, segment := range body[:count] {
		if cell := p.cell(segment); cell >= 0 {
			p.blocked[cell] = true
		}
	}
}

func (p position) survives(cell, health int) bool {
	return cell >= 0 && !p.blocked[cell] && p.healthAfter(cell, health) > 0
}

func (p position) healthAfter(cell, health int) int {
	if p.constrictor || p.food[cell] {
		return 100
	}
	return health - 1 - p.hazardDamage*p.hazards[cell]
}

type opponentMap struct {
	danger []bool
	attack []float64
	dist   []int
}

func (p position) mapOpponents(request moveRequest) opponentMap {
	size := len(p.blocked)
	o := opponentMap{danger: make([]bool, size), attack: make([]float64, size), dist: newDistances(size)}
	queue := make([]int, 0, size)
	for _, enemy := range request.Board.Snakes {
		if enemy.ID == request.You.ID || len(enemy.Body) == 0 {
			continue
		}
		head := p.cell(enemy.Body[0])
		if head < 0 {
			continue
		}
		if o.dist[head] < 0 {
			o.dist[head] = 0
			queue = append(queue, head)
		}
		options := 0
		for _, cell := range p.neighbor[head] {
			if p.survives(cell, enemy.Health) {
				options++
			}
		}
		for _, cell := range p.neighbor[head] {
			if !p.survives(cell, enemy.Health) {
				continue
			}
			if len(enemy.Body) >= len(request.You.Body) {
				o.danger[cell] = true
			} else {
				o.attack[cell] += 12 / float64(options)
			}
		}
	}
	for i := 0; i < len(queue); i++ {
		for _, next := range p.neighbor[queue[i]] {
			if next >= 0 && o.dist[next] < 0 && !p.blocked[next] {
				o.dist[next] = o.dist[queue[i]] + 1
				queue = append(queue, next)
			}
		}
	}
	return o
}

func newDistances(size int) []int {
	dist := make([]int, size)
	for i := range dist {
		dist[i] = -1
	}
	return dist
}

type area struct {
	cells, territory, exits, safeCells int
	foodDistance                       int
}

func (p position) measure(start int, enemyDist []int) area {
	dist := newDistances(len(p.blocked))
	queue := make([]int, 1, len(p.blocked))
	queue[0] = start
	dist[start] = 0
	result := area{foodDistance: -1}
	for i := 0; i < len(queue); i++ {
		cell := queue[i]
		distance := dist[cell]
		result.cells++
		if enemyDist[cell] < 0 || distance+1 < enemyDist[cell] {
			result.territory++
		}
		if p.hazards[cell] == 0 {
			result.safeCells++
		}
		if p.food[cell] && result.foodDistance < 0 {
			result.foodDistance = distance
		}
		for _, next := range p.neighbor[cell] {
			if next < 0 || p.blocked[next] || dist[next] >= 0 {
				continue
			}
			if cell == start {
				result.exits++
			}
			dist[next] = distance + 1
			queue = append(queue, next)
		}
	}
	return result
}

func (p position) constrictorRouteBound(start int) int {
	// The head fills this square permanently, so a path can only use one branch.
	visited := make([]bool, len(p.blocked))
	queue := make([]int, len(p.blocked))
	visited[start] = true
	best := 1
	startColor := (start%p.width + start/p.width) % 2
	for _, first := range p.neighbor[start] {
		if first < 0 || p.blocked[first] || visited[first] {
			continue
		}
		colors := [2]int{}
		colors[startColor] = 1
		queue[0], visited[first] = first, true
		count := 1
		for i := 0; i < count; i++ {
			cell := queue[i]
			colors[(cell%p.width+cell/p.width)%2]++
			for _, next := range p.neighbor[cell] {
				if next >= 0 && !p.blocked[next] && !visited[next] {
					queue[count], visited[next] = next, true
					count++
				}
			}
		}
		// Moves alternate square colors, beginning with the head's color.
		same, opposite := colors[startColor], colors[1-startColor]
		bound := 2 * min(same, opposite)
		if same > opposite {
			bound++
		}
		best = max(best, bound)
	}
	return best
}

func (p position) royaleRefuge(start, health int) (distance, remaining int) {
	if health <= 0 {
		return -1, 0
	}
	type step struct {
		cell, health, distance int
	}
	bestHealth := make([]int, len(p.blocked))
	bestHealth[start] = health
	queue := []step{{cell: start, health: health}}
	for i := 0; i < len(queue); i++ {
		current := queue[i]
		for _, next := range p.neighbor[current.cell] {
			if next < 0 || p.blocked[next] {
				continue
			}
			if p.food[next] {
				return current.distance + 1, 100
			}
			health := p.healthAfter(next, current.health)
			if health <= bestHealth[next] {
				continue
			}
			if p.hazards[next] == 0 {
				return current.distance + 1, health
			}
			bestHealth[next] = health
			queue = append(queue, step{cell: next, health: health, distance: current.distance + 1})
		}
	}
	return -1, 0
}

func (p position) score(cell int, you snake, o opponentMap) float64 {
	a := p.measure(cell, o.dist)
	score := 1.4*float64(a.cells) + 0.8*float64(a.territory) + 3*float64(a.exits)
	score += o.attack[cell]
	x, y := cell%p.width, cell/p.width
	score -= 0.1 * (math.Abs(float64(2*x-p.width+1)) + math.Abs(float64(2*y-p.height+1)))
	if a.exits == 0 {
		score -= 80
	}
	if p.constrictor {
		return score - 1.5*float64(a.cells-p.constrictorRouteBound(cell))
	}
	score -= 4 * float64(max(0, len(you.Body)+2-a.cells))
	if a.foodDistance >= 0 {
		hunger := float64(max(0, 65-you.Health))
		foodValue := 15 + 1.3*hunger
		if p.standardGroup {
			foodValue += 4 * float64(max(0, 12-len(you.Body)))
			if a.foodDistance == 0 {
				foodValue += 18
			}
		}
		score += foodValue / float64(a.foodDistance+1)
	}
	if p.royale || p.hazards[cell] > 0 {
		health := p.healthAfter(cell, you.Health)
		damage := max(0, you.Health-1-health)
		score += 0.8*float64(a.safeCells) - 1.2*float64(damage)
		if p.royale && damage > 0 {
			distance, refuge := p.royaleRefuge(cell, health)
			if distance < 0 {
				score -= 180
			} else {
				score -= float64(3*distance + max(0, 35-refuge))
			}
		}
	}
	return score
}

func chooseMove(request moveRequest) string {
	if !request.valid() {
		return directions[0].name
	}
	p := newPosition(request)
	opponents := p.mapOpponents(request)
	head := p.cell(request.You.Body[0])
	bestDirection := directions[0].name
	bestSafety, bestScore := 0, math.Inf(-1)
	for i, cell := range p.neighbor[head] {
		if cell < 0 || p.blocked[cell] {
			continue
		}
		safety := 1
		if p.survives(cell, request.You.Health) {
			safety = 2
			if !opponents.danger[cell] {
				safety = 3
			}
		}
		score := p.score(cell, request.You, opponents)
		if safety > bestSafety || (safety == bestSafety && score > bestScore) {
			bestDirection, bestSafety, bestScore = directions[i].name, safety, score
		}
	}
	if p.constrictor {
		return chooseConstrictorRollout(request, p, opponents, bestDirection)
	}
	return chooseDuelMove(request, p, opponents, bestDirection)
}
