// Showcase renders the report pictured in the README: headings, a chart
// with a caption, a table, math, a footnote and page numbers.
//
//	go run ./examples/showcase
package main

import (
	"log"

	"github.com/arthurhrc/kardec"
	"github.com/arthurhrc/kardec/chart"
	_ "github.com/arthurhrc/kardec/render"
)

func main() {
	doc := kardec.New(kardec.PageA4, kardec.MarginsNormal).
		SetTitle("Energy use, 2025").
		SetTagged("en").
		EnablePDFA().
		Header(kardec.Text("Energy use, 2025")).
		Footer(kardec.Text("Page {{page}} of {{totalPages}}"))

	doc.Heading(1, kardec.Text("Energy use, 2025"))
	doc.Paragraph(
		kardec.Text("The building used "), kardec.Bold("12% less energy"),
		kardec.Text(" than in 2024"), doc.Footnote("Measured at the main meter, corrected for the number of working days."),
		kardec.Text(". Most of the drop came from the new lighting, installed in April. "),
		kardec.Text("The figures behind this report are in the "),
		kardec.Colored(kardec.Link("public dataset", "https://example.com/data"), kardec.HexColor("#0563C1")),
		kardec.Text("."),
	).Justify()

	doc.Heading(2, kardec.Text("By quarter"))
	bars := chart.Bar(chart.BarChart{
		YLabel: "MWh",
		Series: []chart.BarSeries{
			{Label: "Q1", Value: 412}, {Label: "Q2", Value: 355},
			{Label: "Q3", Value: 338}, {Label: "Q4", Value: 361},
		},
	})
	doc.Image(bars.Render(430, 190)).Center().
		Alt("Bar chart: Q1 412, Q2 355, Q3 338 and Q4 361 MWh").
		Label("quarters").Caption("Energy use per quarter, in MWh.").Build()
	doc.Paragraph(
		doc.Ref("quarters"), kardec.Text(" shows the effect of the change: the second quarter is the first one below 400 MWh."),
	)

	doc.Heading(2, kardec.Text("Method"))
	doc.Paragraph(
		kardec.Text("Each reading "), kardec.InlineMath("x_i"),
		kardec.Text(" is divided by the working days "), kardec.InlineMath("d_i"),
		kardec.Text(" of its month, and the spread is the standard deviation:"),
	)
	doc.Math(`s = \sqrt{\frac{1}{n} \sum_{i=1}^{n} (\frac{x_i}{d_i} - m)^2}`)

	doc.Heading(2, kardec.Text("By system"))
	table := doc.Table().
		Columns(
			kardec.Col("System", kardec.Width(0.46)),
			kardec.Col("2024", kardec.Width(0.18), kardec.WithAlignment(kardec.AlignRight)),
			kardec.Col("2025", kardec.Width(0.18), kardec.WithAlignment(kardec.AlignRight)),
			kardec.Col("Change", kardec.Width(0.18), kardec.WithAlignment(kardec.AlignRight)),
		).
		RepeatHeader().
		Borders(kardec.TableBordersHorizontal).
		HeaderShading(kardec.HexColor("#DCE6F1")).
		AlternateRowShading(kardec.HexColor("#F7F9FC"))
	table.Row("System", "2024 (MWh)", "2025 (MWh)", "Change")
	for _, r := range [][4]string{
		{"Heating and cooling", "702", "668", "-5%"},
		{"Lighting", "431", "262", "-39%"},
		{"Data centre", "288", "301", "+5%"},
		{"Lifts", "121", "118", "-2%"},
		{"Kitchen", "74", "71", "-4%"},
		{"Other", "49", "46", "-6%"},
	} {
		table.Row(r[0], r[1], r[2], r[3])
	}
	table.RowCells(
		kardec.NewCell(kardec.Bold("Total")), kardec.NewCell(kardec.Bold("1,665")),
		kardec.NewCell(kardec.Bold("1,466")), kardec.NewCell(kardec.Bold("-12%")),
	)
	table.Build()

	if err := doc.Render("showcase.pdf"); err != nil {
		log.Fatal(err)
	}
	for _, w := range doc.Warnings() {
		log.Print(w)
	}
}
