package heading

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/suite"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
)

func TestHeadingComponentTestSuite(t *testing.T) {
	suite.Run(t, new(HeadingComponentTestSuite))
}

type HeadingComponentTestSuite struct {
	suite.Suite
}

func (t *HeadingComponentTestSuite) TestRender() {
	model := NewComponent("Test Heading")

	updated, _ := model.Update(messages.ComponentSizeMsg{
		Height: 1,
		Width:  300,
	})

	view := updated.(Component).View().Content

	teatest.RequireEqualOutput(t.T(), []byte(view))
}

func (t *HeadingComponentTestSuite) TestUpdate_HeadingChanged() {
	var model tea.Model = NewComponent("Before")

	model, _ = model.Update(messages.ComponentSizeMsg{Height: 1, Width: 20})
	model, _ = model.Update(messages.HeadingChanged{Text: "After"})

	view := ansi.Strip(model.View().Content)

	t.Equal("After", strings.TrimSpace(view))
	t.Len(view, 20)
}
