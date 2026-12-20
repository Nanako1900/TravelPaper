package changes

// MyHeld returns only groups on which this account can make a decision.
// Reclaiming another person's member ID does not transfer approval rights.
func (v *View) MyHeld() []string {
	var out []string
	for _, g := range v.image.Groups {
		if g.UserID == v.Actor.UserID && g.MemberID == v.Actor.MemberID && v.journal().StatusOf(g) == "held" {
			out = append(out, g.ID)
		}
	}
	return out
}
