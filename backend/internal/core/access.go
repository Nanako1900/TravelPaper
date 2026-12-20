package core

import "slices"

// Connection is populated by a verified MCP token, never by a command.
type Connection struct {
	ClientName     string
	BookIDs        []string
	Write          bool
	CanCreateBooks bool
	HoldChanges    bool
}

// Access describes a server-selected operation and the canonical book state.
type Access struct {
	BookID       string
	Write        bool
	HumanOnly    bool
	Create       bool
	Archived     bool
	UndoArchive  bool
	Deleted      bool
	AllowDeleted bool
	// RecoveryMemberID names the last departing member of a deleted book.
	RecoveryMemberID string
	// WithdrawalMemberID is proved from the original, still pending mark.
	WithdrawalMemberID string
}

// Authorize resolves membership from stored rows. Caller-supplied MemberID
// cannot confer rights. A connection further restricts the account.
func Authorize(actor Actor, access Access, members []Record) (Actor, error) {
	actor.MemberID = ""
	if actor.UserID == "" || (actor.Via != Web && actor.Via != MCP) {
		return Actor{}, &Error{Code: Unauthenticated}
	}
	if actor.Via == MCP && (actor.Connection == nil || actor.AIConnectionID == "") {
		return Actor{}, &Error{Code: Unauthenticated}
	}
	if actor.Via == Web && (actor.AIConnectionID != "" || actor.Connection != nil) {
		return Actor{}, &Error{Code: Unauthenticated}
	}
	if !access.Create {
		for _, m := range members {
			if m.Kind != "member" || m.BookID != access.BookID || m.DeletedAt != nil || m.Data.String("_user_id") != actor.UserID {
				continue
			}
			status := m.Data.String("status")
			recovering := actor.Via == Web && access.AllowDeleted && access.Deleted &&
				status == "left" && access.RecoveryMemberID == m.ID
			if status == "active" || recovering {
				actor.MemberID = m.ID
				break
			}
			if actor.Via == Web && access.Write && !access.Deleted && !access.Archived &&
				status == "left" && m.ID == access.WithdrawalMemberID {
				// If the account rejoined, prefer its active membership.
				actor.MemberID = m.ID
			}
		}
		if actor.MemberID == "" || access.Deleted && !access.AllowDeleted {
			return Actor{}, &Error{Code: NotFound}
		}
	}
	if actor.Via == MCP {
		conn := actor.Connection
		if !access.Create && !slices.Contains(conn.BookIDs, access.BookID) {
			return Actor{}, &Error{Code: NotFound}
		}
		if access.HumanOnly {
			return Actor{}, &Error{Code: HumanOnly}
		}
		if (access.Write && !conn.Write) || (access.Create && !conn.CanCreateBooks) {
			return Actor{}, &Error{Code: Forbidden}
		}
	}
	if access.Write && access.Archived && !access.UndoArchive {
		return Actor{}, &Error{Code: BookArchived}
	}
	return actor, nil
}
