package provider

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func excludeOffProviders(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, id := range []string{"a", "b"} {
		if err := Save(Provider{ID: id, Name: id, Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m", "own"}, Unlisted: id == "a"}); err != nil {
			t.Fatal(err)
		}
	}
}

// #2863 is opt-in: a provider switched off still counts by default
// (#2671). With it excluded, requests keep working on the remaining
// model until a second enabled provider brings the group back.
func TestAutoGroupsExcludeOff(t *testing.T) {
	excludeOffProviders(t)
	for _, group := range []Group{
		{ID: "mine", Name: "Mine", Members: []string{"a/m", "b/m"}},
		{ID: "auto-own", Name: "Changed", Members: []string{"b/own", "a/own"}, Routing: Ordered},
	} {
		if err := SaveGroup(group); err != nil {
			t.Fatal(err)
		}
	}
	if err := SetOff("b", true); err != nil {
		t.Fatal(err)
	}
	if AutoGroupsExcludeOffOn() {
		t.Fatal("switched-off providers are excluded by default")
	}
	both := []string{"a/m", "b/m"}
	if group, members, ok := FindGroup("group/auto-m"); !ok || !group.Auto || !slices.Equal(group.Members, both) ||
		len(members) != 1 || members[0].Provider.ID != "a" {
		t.Fatalf("b off by default: group %+v, routes %+v", group, members)
	}
	before, err := read()
	if err != nil {
		t.Fatal(err)
	}
	if err := SetAutoGroupsExcludeOff(true); err != nil {
		t.Fatal(err)
	}
	after, err := read()
	if err != nil {
		t.Fatal(err)
	}
	if !after.AutoGroupsExcludeOff || !AutoGroupsExcludeOffOn() {
		t.Fatal("exclude-off was not saved")
	}
	if !reflect.DeepEqual(before.Groups, after.Groups) {
		t.Fatalf("exclude-off rewrote the user's groups: got %+v, want %+v", after.Groups, before.Groups)
	}
	if group, ok := groupOf(Groups(), "auto-own"); !ok || group.Auto || !slices.Equal(group.Members, []string{"b/own", "a/own"}) {
		t.Fatalf("exclude-off changed the user's auto-own group: %+v", group)
	}
	if group, ok := groupOf(Groups(), "auto-m"); ok {
		t.Fatalf("b excluded, a alone formed %+v", group)
	}
	if got, ok := AutoStandIn("group/auto-m"); !ok || got != "a/m" {
		t.Fatalf("stand-in is %q, %v, want a/m", got, ok)
	}
	if err := SetAutoGroupsOfOne(true); err != nil {
		t.Fatal(err)
	}
	if group, ok := groupOf(Groups(), "auto-m"); !ok || !group.Auto || !slices.Equal(group.Members, []string{"a/m"}) {
		t.Fatalf("groups of one on, want just a/m: %+v", group)
	}
	if err := SetAutoGroupsOfOne(false); err != nil {
		t.Fatal(err)
	}
	if err := SetOff("b", false); err != nil {
		t.Fatal(err)
	}
	if group, ok := groupOf(Groups(), "auto-m"); !ok || !group.Auto || !slices.Equal(group.Members, both) {
		t.Fatalf("b on again, want both members including unlisted a: %+v", group)
	}
}

func TestAutoGroupsExcludeOffRefusesHeldGroup(t *testing.T) {
	for _, test := range []struct {
		name string
		hold func(*Group)
		want string
	}{
		{"member", func(g *Group) { g.Members = append(g.Members, "group/auto-m") }, "auto-m is in Mine"},
		{"classifier", func(g *Group) { g.Effort, g.Classifier = EffortAuto, "group/auto-m" }, "auto-m is Mine's classifier"},
	} {
		t.Run(test.name, func(t *testing.T) {
			excludeOffProviders(t)
			mine := Group{ID: "mine", Name: "Mine", Members: []string{"a/own"}}
			held := mine
			test.hold(&held)
			if err := SaveGroup(held); err != nil {
				t.Fatal(err)
			}
			if err := SetOff("b", true); err != nil {
				t.Fatal(err)
			}
			if err := SetAutoGroupsExcludeOff(true); err == nil || !strings.Contains(err.Error(), test.want+": take it out, or change it to make it yours, first") {
				t.Fatalf("enable with held group: %v, want %q", err, test.want)
			}
			if AutoGroupsExcludeOffOn() {
				t.Fatal("exclude-off was stored after refusal")
			}
			if err := SaveGroup(mine); err != nil {
				t.Fatal(err)
			}
			if err := SetAutoGroupsExcludeOff(true); err != nil {
				t.Fatal(err)
			}
			if _, ok := groupOf(Groups(), "auto-m"); ok || !AutoGroupsExcludeOffOn() {
				t.Fatal("exclude-off did not take effect after the reference was removed")
			}
		})
	}
}
