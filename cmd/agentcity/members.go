package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/fortune710/agentcity/internal/citybuild"
	citysync "github.com/fortune710/agentcity/internal/sync"
)

// sharedCity is a synced city and a client signed in to its server.
func sharedCity(cmd *cobra.Command, host string, path []string) (*citysync.Client, string, error) {
	client, err := syncClient(cmd, host)
	if err != nil {
		return nil, "", err
	}
	root := "."
	if len(path) == 1 {
		root = path[0]
	}
	stored, err := citybuild.Load(root)
	if err != nil {
		return nil, "", fmt.Errorf("no city in %s: run agentcity init first: %w", root, err)
	}
	if stored.CityID == "" {
		return nil, "", fmt.Errorf("%s is not on a server yet: run agentcity sync first", stored.Name)
	}
	return client, stored.CityID, nil
}

// explainMembers says what the user can do about a refusal.
func explainMembers(err error, host, cityID string) error {
	switch {
	case errors.Is(err, citysync.ErrForbidden):
		return fmt.Errorf("only the owner of city %s can manage its members: %w", cityID, err)
	case errors.Is(err, citysync.ErrNoSuchUser):
		return err // the server's message says what to do
	case errors.Is(err, citysync.ErrUnauthorized), errors.Is(err, citysync.ErrNotFound):
		return explainSync(err, host, cityID, "")
	}
	return fmt.Errorf("members: %w", err)
}

// printable keeps what a server sends from steering the user's terminal.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
}

func newMembersCmd(stdout io.Writer) *cobra.Command {
	var host string
	cmd := &cobra.Command{
		Use:   "members",
		Short: "Share a synced city with teammates",
		Long: "Invite GitHub users to a synced city that you own. A viewer can see it,\n" +
			"an editor can also sync changes to it. They must have signed in to the\n" +
			"same server once, with agentcity login or on its website.",
	}
	cmd.PersistentFlags().StringVar(&host, "host", "", "Address of the sync server")
	cmd.AddCommand(newMembersListCmd(stdout, &host), newMembersAddCmd(stdout, &host),
		newMembersRemoveCmd(stdout, &host))
	return cmd
}

func newMembersListCmd(stdout io.Writer, host *string) *cobra.Command {
	return &cobra.Command{
		Use:   "list [path]",
		Short: "List who a city is shared with",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, cityID, err := sharedCity(cmd, *host, args)
			if err != nil {
				return err
			}
			members, err := client.Members(cmd.Context(), cityID)
			if err != nil {
				return explainMembers(err, client.Host, cityID)
			}
			if len(members) == 0 {
				_, err = fmt.Fprintln(stdout, "Only you can see this city. Invite someone with agentcity members add.")
				return err
			}
			slices.SortFunc(members, func(a, b citysync.Member) int { return strings.Compare(a.Username, b.Username) })
			table := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
			for _, m := range members {
				if _, err := fmt.Fprintf(table, "%s\t%s\n", printable(m.Username), printable(m.Role)); err != nil {
					return err
				}
			}
			return table.Flush()
		},
	}
}

func newMembersAddCmd(stdout io.Writer, host *string) *cobra.Command {
	var role string
	cmd := &cobra.Command{
		Use:   "add <github-user> [path]",
		Short: "Invite someone, or change their role",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if role != "viewer" && role != "editor" {
				return fmt.Errorf("--role is editor or viewer, not %q", role)
			}
			client, cityID, err := sharedCity(cmd, *host, args[1:])
			if err != nil {
				return err
			}
			member, err := client.Invite(cmd.Context(), cityID, args[0], role)
			if err != nil {
				return explainMembers(err, client.Host, cityID)
			}
			may := "see it"
			if member.Role == "editor" {
				may = "see and change it"
			}
			_, err = fmt.Fprintf(stdout, "%s can now %s: %s/c/%s\n", printable(member.Username), may, client.Host, cityID)
			return err
		},
	}
	cmd.Flags().StringVar(&role, "role", "viewer", "What they may do: viewer or editor")
	return cmd
}

func newMembersRemoveCmd(stdout io.Writer, host *string) *cobra.Command {
	return &cobra.Command{
		Use:   "remove <github-user> [path]",
		Short: "Stop sharing a city with someone",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, cityID, err := sharedCity(cmd, *host, args[1:])
			if err != nil {
				return err
			}
			members, err := client.Members(cmd.Context(), cityID)
			if err != nil {
				return explainMembers(err, client.Host, cityID)
			}
			at := slices.IndexFunc(members, func(m citysync.Member) bool { return strings.EqualFold(m.Username, args[0]) })
			if at < 0 {
				return fmt.Errorf("%s is not a member of this city", printable(args[0]))
			}
			if err := client.Uninvite(cmd.Context(), cityID, members[at].UserID); err != nil {
				return explainMembers(err, client.Host, cityID)
			}
			_, err = fmt.Fprintf(stdout, "%s can no longer see it\n", printable(members[at].Username))
			return err
		},
	}
}
