package mac

import "testing"

func TestLeftPositions(t *testing.T) {
	const first = "status:chat::main"
	const second = "status:sync::item"
	const helper = "status:chat.helper::audio"
	positions := map[string]float64{
		"module:clock": 0, "status:local.menvia.desktop::Menvia": 744,
		first: 312.5, helper: 456, second: 678, "status:chat.other::main": 500,
	}
	moves := leftPositions(positions, []string{"chat", "chat.helper"})
	if len(moves) != 2 || moves[first][0] != positions[first] || moves[first][1] <= 744 ||
		moves[helper][0] != positions[helper] || moves[helper][1] <= moves[first][1] {
		t.Fatal(moves)
	}
	for key, move := range moves {
		positions[key] = move[1]
	}
	if next := leftPositions(positions, []string{"sync"}); len(next) != 1 || next[second][1] <= positions[helper] {
		t.Fatal(next)
	}
	if again := leftPositions(positions, []string{"chat", "chat.helper"}); len(again) != 0 {
		t.Fatal("already left", again)
	}
	if missing := leftPositions(positions, []string{"other"}); len(missing) != 0 {
		t.Fatal("unknown app", missing)
	}
}
