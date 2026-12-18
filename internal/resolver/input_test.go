package resolver_test

import (
	"ow-cn-stats-tool/internal/resolver"
	"slices"
	"testing"
)

func TestPastedChatAndLocalSearch(t *testing.T) {
	for _, row := range []struct {
		input   string
		tags    []string
		local   string
		invalid bool
	}{
		{" [队伍]：星\u200b河 ＃ １２３４５，另一位（Rush#8999） 星河#12345", []string{"星河#12345", "Rush#8999"}, "", false},
		{" 00012345 ", nil, "00012345", false},
		{"蓝队主坦", nil, "蓝队主坦", false},
		{"星河#1", nil, "", true}, {"名字#123456789", nil, "", true}, {"#12345", nil, "", true},
	} {
		q, err := resolver.Parse(row.input)
		if (err != nil) != row.invalid || q.Local != row.local || !slices.Equal(q.Tags, row.tags) {
			t.Errorf("%q: %+v %v", row.input, q, err)
		}
	}
}
