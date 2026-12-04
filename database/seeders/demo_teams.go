package seeders

import (
	"fmt"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
)

// planTeams plays the team stories through the real services: invitations
// accepted, declined, revoked, expired and still pending; role changes; a
// member removed (their API token revoked with it), one who left, a team
// deleted under its member; a team at its seat cap (I4).
func (d *demo) planTeams() {
	// Acme Inc — every role, a renamed team, a removed admin.
	d.found("acme", "demo", "Acme")
	d.rename("acme", "demo", "Acme Inc", d.joinedAt("demo").AddDays(1))
	d.join("acme", "demo", "budi", services.RoleAdmin)
	d.join("acme", "demo", "citra", services.RoleEditor)
	d.join("acme", "budi", "dimas", services.RoleEditor)
	d.join("acme", "demo", "eko", services.RoleAdmin)
	d.setRole("acme", "demo", "dimas", services.RoleViewer, d.ago(50, 10, 15))
	d.remove("acme", "demo", "eko", d.ago(45, 11, 0))
	d.invite("acme", "budi", "old.contact@saas.test", services.RoleViewer, d.ago(12, 13, 0))
	d.invite("acme", "demo", "newbie@saas.test", services.RoleEditor, d.ago(2, 16, 20))

	// Globex Corp — five invited seats: at the default cap.
	d.found("globex", "hana", "Globex Corp")
	d.join("globex", "hana", "ivan", services.RoleViewer)
	d.join("globex", "hana", "joko", services.RoleEditor)
	d.join("globex", "hana", "kiki", services.RoleViewer)
	d.join("globex", "hana", "lina", services.RoleViewer)
	d.join("globex", "hana", "mira", services.RoleEditor)
	d.setRole("globex", "hana", "ivan", services.RoleAdmin, d.ago(55, 9, 40))

	// Initech — a member who left; an invitation waiting for an existing user.
	d.found("initech", "nina", "Initech")
	d.join("initech", "nina", "oscar", services.RoleViewer)
	d.join("initech", "nina", "fajar", services.RoleEditor)
	d.leave("initech", "fajar", d.ago(12, 17, 30))
	d.invite("initech", "nina", "putri@saas.test", services.RoleEditor, d.ago(3, 10, 5))

	// Umbrella Labs.
	d.found("umbrella", "rudi", "Umbrella Labs")
	d.join("umbrella", "rudi", "yusuf", services.RoleEditor)
	d.join("umbrella", "rudi", "zaki", services.RoleViewer)

	// Stark Studio — Putri declined their invitation.
	d.found("stark", "sinta", "Stark Studio")
	d.join("stark", "sinta", "teguh", services.RoleViewer)
	d.decline("stark", "sinta", "putri", d.ago(6, 11, 0), d.ago(5, 19, 45))

	// Wayne Enterprises — an invitation revoked before it was used.
	d.found("wayne", "tono", "Wayne Enterprises")
	d.join("wayne", "tono", "umar", services.RoleAdmin)
	d.join("wayne", "tono", "vera", services.RoleViewer)
	d.revoke("wayne", "tono", "contractor@saas.test", services.RoleViewer, d.ago(20, 10, 0), d.ago(18, 15, 20))

	// Gilang deleted his first team (Wulan lost her seat), then began again.
	d.found("gilang-temp", "gilang", "Gilang Temp")
	d.join("gilang-temp", "gilang", "wulan", services.RoleEditor)
	d.deleteTeam("gilang-temp", "gilang", d.ago(30, 20, 0))
	d.found("gilang", "gilang", "Gilang Studio", d.ago(29, 9, 0))
	d.join("gilang", "gilang", "xena", services.RoleViewer)

	// Free teams without billing history.
	d.found("sinar", "agus", "Sinar Jaya Logistik")
	d.join("sinar", "agus", "bella", services.RoleEditor)
	d.join("sinar", "agus", "cahyo", services.RoleViewer)
	d.join("sinar", "agus", "edo", services.RoleViewer)
	d.found("pelita", "dewi", "Pelita Edu")
	d.join("pelita", "dewi", "rina", services.RoleEditor)
	d.found("arunika", "fitri", "Arunika Studio")
	d.join("arunika", "fitri", "galih", services.RoleEditor)
	d.join("arunika", "fitri", "hesti", services.RoleAdmin)
	d.join("arunika", "hesti", "irfan", services.RoleViewer)
	d.found("bumi", "jessica", "Bumi Hijau Farm")
	d.join("bumi", "jessica", "kevin", services.RoleEditor)
}

// found: the owner creates their team right after signing up.
func (d *demo) found(teamKey, ownerKey, name string, when ...*carbon.Carbon) {
	at := d.joinedAt(ownerKey).AddMinutes(10)
	if len(when) > 0 {
		at = when[0]
	}
	d.teamAt[teamKey] = at
	d.at(at, func() {
		owner := d.users[ownerKey]
		team, err := services.NewTeamService().CreateTeam(owner, name)
		if err != nil {
			d.check(err, "create team "+name)
			return
		}
		d.created("teams", team.ID, at)
		d.stampMembership(team, owner, at)
		team.CreatedAt = dt(at)
		d.teams[teamKey] = team
		d.log(d.asUser(ownerKey), "team.create", "team", &team.ID, &team.ID, nil, at)
	})
}

func (d *demo) rename(teamKey, actorKey, name string, at *carbon.Carbon) {
	d.at(at, func() {
		team := d.teams[teamKey]
		d.check(services.NewTeamService().RenameTeam(d.users[actorKey], team, name), "rename "+team.Name)
		d.stamp("teams", team.ID, map[string]any{"updated_at": dt(at)})
		d.log(d.asUser(actorKey), "team.rename", "team", &team.ID, &team.ID, nil, at)
	})
}

// join: invited the day before signing up (no account yet, so no in-app
// invitation), then the new account accepts the link (I3).
func (d *demo) join(teamKey, inviterKey, userKey, role string) {
	accepted := d.joinedAt(userKey).AddMinutes(4)
	invited := accepted.Copy().SubHours(20)
	if floor := d.teamAt[teamKey].Copy().AddMinutes(30); invited.Lt(floor) {
		invited = floor
	}
	email := d.people[userKey].email
	var raw string
	d.at(invited, func() {
		team := d.teams[teamKey]
		var err error
		if raw, err = services.NewInvitationService().Invite(d.users[inviterKey], team, email, role); err != nil {
			d.check(err, fmt.Sprintf("invite %s to %s", email, team.Name))
			return
		}
		if invitation := d.invitationFor(team, email); invitation != nil {
			d.created("team_invitations", invitation.ID, invited)
		}
		d.log(d.asUser(inviterKey), "invite.create", "team", &team.ID, &team.ID, map[string]any{"email": email, "role": role}, invited)
	})
	d.at(accepted, func() {
		team, user := d.teams[teamKey], d.users[userKey]
		d.during(accepted, func() {
			_, err := services.NewInvitationService().Accept(user, raw)
			d.check(err, fmt.Sprintf("accept %s into %s", email, team.Name))
		})
		if invitation := d.invitationFor(team, email); invitation != nil {
			d.stamp("team_invitations", invitation.ID, map[string]any{
				"updated_at": dt(accepted), "expires_at": dt(invited.Copy().AddDays(7)), "accepted_at": dt(accepted),
			})
		}
		d.stampMembership(team, user, accepted)
		d.log(d.asUser(userKey), "invite.accept", "team", &team.ID, &team.ID, nil, accepted)
	})
}

// invite leaves an invitation open; one sent more than 7 days ago has expired.
func (d *demo) invite(teamKey, inviterKey, email, role string, at *carbon.Carbon) {
	d.sendInvite(teamKey, inviterKey, email, role, at, true)
}

// sendInvite stores the invitation; its expiry is moved back with it only
// when nothing is done with it later (the services check expiry against now).
func (d *demo) sendInvite(teamKey, inviterKey, email, role string, at *carbon.Carbon, final bool) {
	d.at(at, func() {
		team := d.teams[teamKey]
		d.during(at, func() {
			_, err := services.NewInvitationService().Invite(d.users[inviterKey], team, email, role)
			d.check(err, fmt.Sprintf("invite %s to %s", email, team.Name))
		})
		if invitation := d.invitationFor(team, email); invitation != nil {
			values := map[string]any{"created_at": dt(at), "updated_at": dt(at)}
			if final {
				values["expires_at"] = dt(at.Copy().AddDays(7))
			}
			d.stamp("team_invitations", invitation.ID, values)
		}
		d.log(d.asUser(inviterKey), "invite.create", "team", &team.ID, &team.ID, map[string]any{"email": email, "role": role}, at)
	})
}

// decline: an existing user turns an invitation down from their inbox.
func (d *demo) decline(teamKey, inviterKey, userKey string, invited, declined *carbon.Carbon) {
	d.sendInvite(teamKey, inviterKey, d.people[userKey].email, services.RoleViewer, invited, false)
	d.at(declined, func() {
		team, user := d.teams[teamKey], d.users[userKey]
		invitation := d.invitationFor(team, user.Email)
		if invitation == nil {
			d.check(fmt.Errorf("missing invitation"), "decline")
			return
		}
		d.markRead(user, "invite.received", declined)
		d.during(declined, func() {
			_, err := services.NewInvitationService().DeclineReceived(user, invitation.ID)
			d.check(err, "decline "+team.Name)
		})
		d.log(d.asUser(userKey), "invite.decline", "team", &team.ID, &team.ID, map[string]any{"email": user.Email}, declined)
	})
}

// revoke: the inviter withdraws an invitation before it is used.
func (d *demo) revoke(teamKey, inviterKey, email, role string, invited, revoked *carbon.Carbon) {
	d.sendInvite(teamKey, inviterKey, email, role, invited, false)
	d.at(revoked, func() {
		team := d.teams[teamKey]
		invitation := d.invitationFor(team, email)
		if invitation == nil {
			d.check(fmt.Errorf("missing invitation"), "revoke")
			return
		}
		d.check(services.NewInvitationService().Revoke(d.users[inviterKey], team, invitation), "revoke "+email)
		d.log(d.asUser(inviterKey), "invite.revoke", "team", &team.ID, &team.ID, map[string]any{"email": email}, revoked)
	})
}

func (d *demo) setRole(teamKey, actorKey, memberKey, role string, at *carbon.Carbon) {
	d.at(at, func() {
		team, member := d.teams[teamKey], d.users[memberKey]
		d.during(at, func() {
			d.check(services.NewTeamService().SetRole(d.users[actorKey], team, member, role), "set role of "+member.Email)
		})
		d.stamp("team_user", d.membershipID(team, member), map[string]any{"updated_at": dt(at)})
		d.log(d.asUser(actorKey), "member.permissions_changed", "user", &member.ID, &team.ID, map[string]any{"role": role}, at)
	})
}

// remove: the owner removes a member; their API tokens for the team are
// revoked with the membership (I15).
func (d *demo) remove(teamKey, actorKey, memberKey string, at *carbon.Carbon) {
	d.at(at, func() {
		team, member := d.teams[teamKey], d.users[memberKey]
		var live []models.ApiToken
		_ = facades.Orm().Query().Where("user_id", member.ID).Where("team_id", team.ID).WhereNull("revoked_at").Get(&live)
		d.during(at, func() {
			d.check(services.NewTeamService().RemoveMember(d.users[actorKey], team, member), "remove "+member.Email)
		})
		for _, token := range live {
			d.stamp("api_tokens", token.ID, map[string]any{"revoked_at": dt(at)})
		}
	})
}

// leave: a member leaves on their own; the owner is told.
func (d *demo) leave(teamKey, memberKey string, at *carbon.Carbon) {
	d.at(at, func() {
		team, member := d.teams[teamKey], d.users[memberKey]
		d.during(at, func() {
			d.check(services.NewTeamService().LeaveTeam(member, team), "leave "+team.Name)
		})
	})
}

// deleteTeam: the owner deletes the team; every member is told.
func (d *demo) deleteTeam(teamKey, ownerKey string, at *carbon.Carbon) {
	d.at(at, func() {
		team := d.teams[teamKey]
		d.log(d.asUser(ownerKey), "team.delete", "team", &team.ID, &team.ID, nil, at)
		d.during(at, func() {
			d.check(services.NewTeamService().DeleteTeam(d.users[ownerKey], team), "delete "+team.Name)
		})
		delete(d.teams, teamKey)
	})
}

func (d *demo) invitationFor(team *models.Team, email string) *models.TeamInvitation {
	var row models.TeamInvitation
	if err := facades.Orm().Query().Where("team_id", team.ID).Where("email", email).OrderByDesc("id").First(&row); err != nil || row.ID == 0 {
		return nil
	}

	return &row
}

func (d *demo) membershipID(team *models.Team, user *models.User) uint {
	var row models.TeamUser
	_ = facades.Orm().Query().Where("team_id", team.ID).Where("user_id", user.ID).First(&row)

	return row.ID
}

func (d *demo) stampMembership(team *models.Team, user *models.User, at *carbon.Carbon) {
	if id := d.membershipID(team, user); id != 0 {
		d.created("team_user", id, at)
	}
}

// markRead marks a user's notifications of a type, stored by at, read at at.
func (d *demo) markRead(user *models.User, kind string, at *carbon.Carbon) {
	_, err := facades.Orm().Query().Table("notifications").Where("user_id", user.ID).Where("type", kind).WhereNull("read_at").
		Where("created_at <= ?", dt(at)).Update("read_at", dt(at))
	d.check(err, "mark read")
}
