package domain

import "testing"

func TestBuildResourceIDDeterministic(t *testing.T) {
	id1 := BuildResourceID("GitHub", "Owner/Repo", ".agents/skills/demo/SKILL.md")
	id2 := BuildResourceID("github", "owner/repo", ".agents/skills/demo/SKILL.md")
	id3 := BuildResourceID("github", "owner/repo", "prompts/other.md")

	if id1 != id2 {
		t.Fatalf("同一仓库同路径应生成相同 ID: %s vs %s", id1, id2)
	}
	if id1 == id3 {
		t.Fatalf("不同路径不应碰撞 ID: %s", id1)
	}
}

func TestResourceStatusTransitions(t *testing.T) {
	if !StatusDraft.CanTransitionTo(StatusActive) {
		t.Fatalf("draft 应允许流转到 active")
	}
	if !StatusActive.CanTransitionTo(StatusArchived) {
		t.Fatalf("active 应允许流转到 archived")
	}
	if !StatusArchived.CanTransitionTo(StatusActive) {
		t.Fatalf("archived 应允许恢复到 active")
	}
	if StatusActive.CanTransitionTo(StatusInvalid) {
		t.Fatalf("active 不应直接人工流转为 invalid")
	}
	if StatusInvalid.CanTransitionTo(StatusActive) {
		t.Fatalf("invalid 未经重新采集或人工置草稿前不应直接变为 active")
	}
}
