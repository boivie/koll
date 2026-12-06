package domain

// Actor is who makes a change: a member, the clock (a wait expiring), or the
// operator (someone with the server's data directory, bootstrapping the first
// admin or recovering access). History records the clock and the operator as
// no actor.
type Actor struct {
	memberID int64 // 0 for the clock and the operator
	operator bool
}

// MemberActor is a change made by the member with this id.
func MemberActor(id int64) Actor { return Actor{memberID: id} }

// ClockActor is a change the scheduler makes because time passed.
func ClockActor() Actor { return Actor{} }

// OperatorActor is a change made from the server host, by whoever can read
// the data directory, so it is trusted with every admin action.
func OperatorActor() Actor { return Actor{operator: true} }

// IsClock reports whether the clock is the actor.
func (a Actor) IsClock() bool { return a.memberID == 0 && !a.operator }

// IsOperator reports whether the operator is the actor.
func (a Actor) IsOperator() bool { return a.operator }

// MemberID is the acting member's id, and false for the clock or the operator.
func (a Actor) MemberID() (int64, bool) { return a.memberID, a.memberID != 0 }
