package visualization

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"strings"

	"github.com/mcpdb/mcpdb/internal/mcp"
)

// ChartRenderer handles converting visualization specs into actual charts
type ChartRenderer struct{}

// NewChartRenderer creates a new chart renderer
func NewChartRenderer() *ChartRenderer {
	return &ChartRenderer{}
}

// RenderChart renders a visualization spec into HTML/JS for web display
func (cr *ChartRenderer) RenderChart(spec *mcp.VisualizationSpec) (string, error) {
	switch spec.Type {
	case "bar":
		return cr.renderBarChart(spec)
	case "line":
		return cr.renderLineChart(spec)
	case "pie":
		return cr.renderPieChart(spec)
	case "scatter":
		return cr.renderScatterChart(spec)
	case "table":
		return cr.renderTable(spec)
	default:
		return "", fmt.Errorf("unsupported chart type: %s", spec.Type)
	}
}

// RenderChartAsImage renders a visualization spec as a base64-encoded image
func (cr *ChartRenderer) RenderChartAsImage(spec *mcp.VisualizationSpec) (string, error) {
	// For now, return HTML that can be converted to image by frontend
	// In a production environment, you might use libraries like go-chart or integrate with puppeteer
	html, err := cr.RenderChart(spec)
	if err != nil {
		return "", err
	}

	// Return as data URL
	return fmt.Sprintf("data:text/html;base64,%s", base64.StdEncoding.EncodeToString([]byte(html))), nil
}

func (cr *ChartRenderer) renderBarChart(spec *mcp.VisualizationSpec) (string, error) {
	tmpl := `
<div class="chart-container">
    <h3>{{.Title}}</h3>
    <canvas id="chart-{{.ID}}" width="400" height="300"></canvas>
    <script src="https://cdn.jsdelivr.net/npm/chart.js"></script>
    <script>
        const ctx = document.getElementById('chart-{{.ID}}').getContext('2d');
        new Chart(ctx, {
            type: 'bar',
            data: {{.DataJSON}},
            options: {{.OptionsJSON}}
        });
    </script>
    <p class="chart-description">{{.Description}}</p>
</div>`

	templateData := cr.prepareTemplateData(spec)
	return cr.renderTemplate(tmpl, templateData)
}

func (cr *ChartRenderer) renderLineChart(spec *mcp.VisualizationSpec) (string, error) {
	tmpl := `
<div class="chart-container">
    <h3>{{.Title}}</h3>
    <canvas id="chart-{{.ID}}" width="400" height="300"></canvas>
    <script src="https://cdn.jsdelivr.net/npm/chart.js"></script>
    <script>
        const ctx = document.getElementById('chart-{{.ID}}').getContext('2d');
        new Chart(ctx, {
            type: 'line',
            data: {{.DataJSON}},
            options: {{.OptionsJSON}}
        });
    </script>
    <p class="chart-description">{{.Description}}</p>
</div>`

	templateData := cr.prepareTemplateData(spec)
	return cr.renderTemplate(tmpl, templateData)
}

func (cr *ChartRenderer) renderPieChart(spec *mcp.VisualizationSpec) (string, error) {
	tmpl := `
<div class="chart-container">
    <h3>{{.Title}}</h3>
    <canvas id="chart-{{.ID}}" width="400" height="300"></canvas>
    <script src="https://cdn.jsdelivr.net/npm/chart.js"></script>
    <script>
        const ctx = document.getElementById('chart-{{.ID}}').getContext('2d');
        new Chart(ctx, {
            type: 'pie',
            data: {{.DataJSON}},
            options: {{.OptionsJSON}}
        });
    </script>
    <p class="chart-description">{{.Description}}</p>
</div>`

	templateData := cr.prepareTemplateData(spec)
	return cr.renderTemplate(tmpl, templateData)
}

func (cr *ChartRenderer) renderScatterChart(spec *mcp.VisualizationSpec) (string, error) {
	tmpl := `
<div class="chart-container">
    <h3>{{.Title}}</h3>
    <canvas id="chart-{{.ID}}" width="400" height="300"></canvas>
    <script src="https://cdn.jsdelivr.net/npm/chart.js"></script>
    <script>
        const ctx = document.getElementById('chart-{{.ID}}').getContext('2d');
        new Chart(ctx, {
            type: 'scatter',
            data: {{.DataJSON}},
            options: {{.OptionsJSON}}
        });
    </script>
    <p class="chart-description">{{.Description}}</p>
</div>`

	templateData := cr.prepareTemplateData(spec)
	return cr.renderTemplate(tmpl, templateData)
}

func (cr *ChartRenderer) renderTable(spec *mcp.VisualizationSpec) (string, error) {
	tmpl := `
<div class="table-container">
    <h3>{{.Title}}</h3>
    <div class="table-responsive">
        <table class="table table-striped">
            <thead>
                <tr>{{range .Headers}}<th>{{.}}</th>{{end}}</tr>
            </thead>
            <tbody>
                {{range .Rows}}
                <tr>{{range .}}<td>{{.}}</td>{{end}}</tr>
                {{end}}
            </tbody>
        </table>
    </div>
    <p class="table-description">{{.Description}}</p>
</div>`

	// Convert data to table format
	tableData := cr.convertToTableData(spec.Data)
	templateData := struct {
		*mcp.VisualizationSpec
		Headers []string
		Rows    [][]string
	}{
		VisualizationSpec: spec,
		Headers:           tableData.Headers,
		Rows:              tableData.Rows,
	}

	return cr.renderTemplate(tmpl, templateData)
}

func (cr *ChartRenderer) renderTemplate(tmpl string, data interface{}) (string, error) {
	t := template.Must(template.New("chart").Parse(tmpl))

	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("failed to execute template: %w", err)
	}

	return buf.String(), nil
}

func (cr *ChartRenderer) convertToTableData(data map[string]interface{}) *TableData {
	// This is a simplified conversion - in practice, you'd want more sophisticated
	// logic to handle different data structures

	headers := []string{}
	rows := [][]string{}

	// Try to extract tabular data from the map
	if datasets, ok := data["datasets"].([]interface{}); ok {
		// Handle Chart.js style data
		for _, dataset := range datasets {
			if ds, ok := dataset.(map[string]interface{}); ok {
				if label, ok := ds["label"].(string); ok {
					headers = append(headers, label)
				}
				if dataPoints, ok := ds["data"].([]interface{}); ok {
					row := make([]string, len(dataPoints))
					for i, point := range dataPoints {
						row[i] = fmt.Sprintf("%v", point)
					}
					rows = append(rows, row)
				}
			}
		}
	} else {
		// Handle simple key-value pairs
		for key, value := range data {
			headers = append(headers, key)
			rows = append(rows, []string{fmt.Sprintf("%v", value)})
		}
	}

	return &TableData{
		Headers: headers,
		Rows:    rows,
	}
}

// TableData represents tabular data structure
type TableData struct {
	Headers []string   `json:"headers"`
	Rows    [][]string `json:"rows"`
}

// TemplateData represents data for template rendering
type TemplateData struct {
	*mcp.VisualizationSpec
	ID          string
	DataJSON    string
	OptionsJSON string
}

// Helper method to prepare template data
func (cr *ChartRenderer) prepareTemplateData(spec *mcp.VisualizationSpec) *TemplateData {
	dataJSON, _ := json.Marshal(spec.Data)
	optionsJSON, _ := json.Marshal(spec.Options)

	return &TemplateData{
		VisualizationSpec: spec,
		ID:                strings.ReplaceAll(strings.ToLower(spec.Title), " ", "-"),
		DataJSON:          string(dataJSON),
		OptionsJSON:       string(optionsJSON),
	}
}
