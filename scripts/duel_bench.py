"""Compare two Battlesnake versions using the official Arena engine."""

import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
from functools import cache
from http.client import HTTPConnection
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import tempfile
import threading
import time


DIRECTIONS = (("up", 0, 1), ("left", -1, 0), ("down", 0, -1), ("right", 1, 0))


@cache
def neighbors(width, height):
    return tuple(
        tuple(
            (y + dy) * width + x + dx if 0 <= x + dx < width and 0 <= y + dy < height else -1
            for _, dx, dy in DIRECTIONS
        )
        for y in range(height)
        for x in range(width)
    )


def distances(start, blocked, adjacency):
    result = [-1] * len(adjacency)
    result[start] = 0
    queue = [start]
    for cell in queue:
        for nxt in adjacency[cell]:
            if nxt >= 0 and nxt not in blocked and result[nxt] < 0:
                result[nxt] = result[cell] + 1
                queue.append(nxt)
    return result


def opponent_move(request, style):
    board = request["board"]
    you = request["you"]
    width, height = board["width"], board["height"]
    adjacency = neighbors(width, height)

    def index(point):
        return point["y"] * width + point["x"]

    def options(head, health):
        return [
            (direction, target)
            for direction, target in enumerate(adjacency[head])
            if target >= 0 and target not in blocked and (health > 1 or target in food)
        ]

    blocked = {index(segment) for snake in board["snakes"] for segment in snake["body"][:-1]}
    food = {index(point) for point in board["food"]}
    head = index(you["body"][0])
    moves = options(head, you["health"])
    if not moves:
        return "up"
    opponent = next(s for s in board["snakes"] if s["id"] != you["id"])
    enemy_head = index(opponent["body"][0])
    enemy_moves = {target for _, target in options(enemy_head, opponent["health"])}
    enemy_longer = len(opponent["body"]) >= len(you["body"])

    if style == "food":
        def score(cell):
            if not food:
                return 0
            x, y = cell % width, cell // width
            return -min(abs(x - meal % width) + abs(y - meal // width) for meal in food)
    else:
        enemy_distances = distances(enemy_head, blocked, adjacency)

        def score(cell):
            us = distances(cell, blocked, adjacency)
            reach = sum(steps >= 0 for steps in us)
            territory = sum(
                steps >= 0 and (enemy_distances[i] < 0 or steps + 1 < enemy_distances[i])
                for i, steps in enumerate(us)
            )
            length = len(you["body"])
            nearest_food = min((us[meal] for meal in food if us[meal] >= 0), default=100)
            hunger = max(0, 60 - you["health"])
            return (
                2 * territory + min(30, reach) - 6 * max(0, length + 1 - reach)
                + (90 + 2 * hunger) / (nearest_food + 1)
            )

    direction, _ = max(moves, key=lambda move: (
        not (enemy_longer and move[1] in enemy_moves), score(move[1])
    ))
    return DIRECTIONS[direction][0]


class Opponents(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def json_response(self, value):
        payload = json.dumps(value).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def do_GET(self):
        self.json_response({"apiversion": "1"})

    def do_POST(self):
        body = self.rfile.read(int(self.headers["Content-Length"]))
        style, route = self.path.strip("/").split("/", 1)
        self.json_response({"move": opponent_move(json.loads(body), style)} if route == "move" else {})

    def log_message(self, *args):
        pass


def start_bot(stack, executable):
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        port = listener.getsockname()[1]
    process = subprocess.Popen(
        [str(executable)],
        env={**os.environ, "PORT": str(port), "GOMAXPROCS": "1"},
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )
    stack.callback(process.wait, timeout=5)
    stack.callback(process.terminate)
    for _ in range(80):
        connection = HTTPConnection("127.0.0.1", port, timeout=0.5)
        try:
            connection.request("GET", "/")
            response = connection.getresponse()
            metadata = json.loads(response.read())
            if response.status != 200 or metadata.get("apiversion") != "1":
                raise RuntimeError(f"Unexpected startup response from {executable}")
            return f"http://127.0.0.1:{port}"
        except OSError:
            if process.poll() is not None:
                break
            time.sleep(0.05)
        finally:
            connection.close()
    raise RuntimeError(f"Could not start {executable}")


def play_match(engine, directory, max_turns, task):
    player, opponent, players, seed, starting_position = task
    ordered = players if starting_position == 0 else tuple(reversed(players))
    report = directory / f"{player}-{opponent}-{seed}-{starting_position}.ndjson"
    command = [
        str(engine), "play", "--format", "json", "-W", "11", "-H", "11", "-g", "standard",
        "-m", "standard", "--timeout", "500", "--seed", str(seed), "--max-turns",
        str(max_turns), "--output", str(report),
    ]
    for label, url in ordered:
        command.extend(("--name", label, "--url", url))
    run = subprocess.run(command, capture_output=True, encoding="utf-8", errors="replace", timeout=60)
    if run.returncode:
        raise RuntimeError(f"{player} vs {opponent}, seed {seed}: {run.stderr[-1800:]}")
    with report.open("rb") as replay:
        replay.seek(max(0, report.stat().st_size - 8192))
        summary = json.loads(replay.read().splitlines()[-1])
    report.unlink()
    winner = summary["winnerName"]
    if not summary["isDraw"] and winner not in {name for name, _ in players}:
        raise RuntimeError(f"Unrecognised winner in game {task}: {winner}")
    return {
        "player": player,
        "opponent": opponent,
        "seed": seed,
        "position": starting_position,
        "result": "draw" if summary["isDraw"] else "win" if winner == player else "loss",
        "turn_limit": "Game stopped at the turn limit" in run.stderr,
        "timeouts": len(re.findall(r"(?i)timed out", run.stderr)),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for flag in ("engine", "baseline", "candidate"):
        parser.add_argument("--" + flag, required=True, type=Path)
    parser.add_argument("--first-seed", type=int, default=2000)
    parser.add_argument("--seeds", type=int, default=16)
    parser.add_argument("--jobs", type=int, default=4)
    parser.add_argument("--max-turns", type=int, default=400)
    parser.add_argument("--opponents", nargs="+", choices=("baseline", "food", "territory"),
                        default=("baseline", "food", "territory"))
    parser.add_argument("--report", type=Path)
    args = parser.parse_args()
    if min(args.seeds, args.jobs, args.max_turns) < 1 or args.first_seed < 0:
        parser.error("seeds, jobs and max-turns must be positive, and first-seed must be nonnegative")
    engine = args.engine.resolve(strict=True)
    with ExitStack() as stack:
        candidate = start_bot(stack, args.candidate.resolve(strict=True))
        baseline = start_bot(stack, args.baseline.resolve(strict=True))
        stock = stack.enter_context(ThreadingHTTPServer(("127.0.0.1", 0), Opponents))
        threading.Thread(target=stock.serve_forever, daemon=True).start()
        stack.callback(stock.shutdown)
        local_url = f"http://127.0.0.1:{stock.server_address[1]}"
        scratch = Path(stack.enter_context(tempfile.TemporaryDirectory(prefix="kirill-duels-")))
        matches = []
        for opponent in dict.fromkeys(args.opponents):
            configurations = [
                ("Candidate", candidate, "Baseline", baseline)
            ] if opponent == "baseline" else [
                ("Baseline", baseline, opponent, f"{local_url}/{opponent}"),
                ("Candidate", candidate, opponent, f"{local_url}/{opponent}"),
            ]
            for player, player_url, enemy, enemy_url in configurations:
                for seed in range(args.first_seed, args.first_seed + args.seeds):
                    for slot in (0, 1):
                        matches.append((player, enemy, ((player, player_url), (enemy, enemy_url)), seed, slot))

        def battle(task):
            return play_match(engine, scratch, args.max_turns, task)

        with ThreadPoolExecutor(max_workers=args.jobs) as pool:
            games = list(pool.map(battle, matches))

    for player, opponent in dict.fromkeys((game["player"], game["opponent"]) for game in games):
        sample = [game for game in games if (game["player"], game["opponent"]) == (player, opponent)]
        record = Counter(game["result"] for game in sample)
        score = (record["win"] + 0.5 * record["draw"]) / len(sample)
        timeouts = sum(game["timeouts"] for game in sample)
        capped = sum(game["turn_limit"] for game in sample)
        print(f'{player} vs {opponent}: {record["win"]}-{record["draw"]}-{record["loss"]} '
              f'({score:.1%}), {timeouts} timeouts, {capped} turn-limit draws')
    if args.report:
        args.report.write_text(json.dumps(games, indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
