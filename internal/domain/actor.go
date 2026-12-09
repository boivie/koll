package domain

// Actor is who makes a change: a member, the clock (a wait expiring), or the
// operator (someone with the server's data directory, bootstrapping the first
// admin or recovering access). History records the clock and the operator as
// no actor.
//
// A member acting with an API token also carries the token, whether it is
// session-only, and the task session the request was sent in, if any: they
// decide which tasks the member may write to (see bindSession).
type Actor struct {
	memberID    int64 // 0 for the clock and the operator
	operator    bool
	token       int64 // the API token, 0 for none
	sessionOnly bool
	session     int64 // the task session the request was sent in, 0 for none
}

// MemberActor is a change made by the member with this id.
func MemberActor(id int64) Actor { return Actor{memberID: id} }

// ClockActor is a change the scheduler makes because time passed.
func ClockActor() Actor { return Actor{} }

// OperatorActor is a change made from the server host, by whoever can read
// the data directory, so it is trusted with every admin action.
func OperatorActor() Actor { return Actor{operator: true} }

// WithToken is the actor acting with an API token: its id, and whether the
// token is session-only.
func (a Actor) WithToken(id int64, sessionOnly bool) Actor {
	a.token, a.sessionOnly = id, sessionOnly
	return a
}

// InSession is the actor acting inside the task session with this id.
func (a Actor) InSession(id int64) Actor {
	a.session = id
	return a
}

// Session is the task session the actor acts in, and false outside one.
func (a Actor) Session() (int64, bool) { return a.session, a.session != 0 }

// IsClock reports whether the clock is the actor.
func (a Actor) IsClock() bool { return a.memberID == 0 && !a.operator }

// IsOperator reports whether the operator is the actor.
func (a Actor) IsOperator() bool { return a.operator }

// MemberID is the acting member's id, and false for the clock or the operator.
func (a Actor) MemberID() (int64, bool) { return a.memberID, a.memberID != 0 }
