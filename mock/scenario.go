package mock

// Scenario names a procedurally generated hand-tracking sequence.
//
// Every scenario is periodic, so looping its recording produces a seamless clip
// of any length.
type Scenario string

// The scenarios this package can generate.
const (
	// NoHands is an empty field of view.
	NoHands Scenario = "noHands"
	// IdleRightHand is a single relaxed right hand, gently swaying.
	IdleRightHand Scenario = "idleRightHand"
	// BothHandsIdle is two relaxed hands, held apart.
	BothHandsIdle Scenario = "bothHandsIdle"
	// OpenClose is a right hand cycling between an open palm and a fist.
	OpenClose Scenario = "openClose"
	// Pinch is a right hand cycling through a thumb-to-index pinch.
	Pinch Scenario = "pinch"
	// Wave is a right hand sweeping side to side.
	Wave Scenario = "wave"
)

// Scenarios returns every scenario, in a stable order.
func Scenarios() []Scenario {
	return []Scenario{NoHands, IdleRightHand, BothHandsIdle, OpenClose, Pinch, Wave}
}

// Valid reports whether s is one of the generated scenarios.
func (s Scenario) Valid() bool {
	for _, known := range Scenarios() {
		if s == known {
			return true
		}
	}
	return false
}

func (s Scenario) String() string { return string(s) }
