package main

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/shopspring/decimal"
)

type Cost struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type CalculationResponse struct {
	SalePrice string `json:"salePrice"`
	TotalCost string `json:"totalCost"`
	Costs     []Cost `json:"costs"`
}

type CalculationRequest struct {
	WeightGrams        decimal.Decimal  `json:"weightGrams"`
	FilamentPricePerKg decimal.Decimal  `json:"filamentPricePerKg"`
	PrintHours         decimal.Decimal  `json:"printHours"`
	EnergyCentsPerKwh  decimal.Decimal  `json:"energyCentsPerKwh"`
	PowerWatts         decimal.Decimal  `json:"powerWatts"`
	MarkupPercent      *decimal.Decimal `json:"markupPercent"`
}

func (cr CalculationRequest) Validate() map[string]string {
	errs := map[string]string{}

	positives := map[string]decimal.Decimal{
		"weightGrams":        cr.WeightGrams,
		"filamentPricePerKg": cr.FilamentPricePerKg,
		"printHours":         cr.PrintHours,
		"energyCentsPerKwh":  cr.EnergyCentsPerKwh,
		"powerWatts":         cr.PowerWatts,
	}
	for field, value := range positives {
		if !value.IsPositive() {
			errs[field] = "must be greater than zero"
		}
	}

	if cr.MarkupPercent == nil {
		errs["markupPercent"] = "is required"
	} else if cr.MarkupPercent.IsNegative() {
		errs["markupPercent"] = "cannot be negative"
	}
	return errs
}

func (cr CalculationRequest) energyCost() decimal.Decimal {
	kWh := cr.PrintHours.Mul(cr.PowerWatts).Shift(-3)
	return kWh.Mul(cr.EnergyCentsPerKwh).Shift(-2)
}

func (cr CalculationRequest) filamentCost() decimal.Decimal {
	return cr.WeightGrams.Mul(cr.FilamentPricePerKg).Shift(-3)
}

func (cr CalculationRequest) addMarkup(cost decimal.Decimal) decimal.Decimal {
	return cost.Mul(decimal.NewFromInt(1).Add(cr.MarkupPercent.Shift(-2))) // 1 + markupPercent/100
}

func (cr CalculationRequest) Calculate() CalculationResponse {
	filament := cr.filamentCost().Round(2)
	energy := cr.energyCost().Round(2)
	cost := filament.Add(energy)
	return CalculationResponse{
		Costs: []Cost{
			{Name: "filament", Value: formatPrice(filament)},
			{Name: "energy", Value: formatPrice(energy)},
		},
		TotalCost: formatPrice(cost),
		SalePrice: formatPrice(cr.addMarkup(cost)),
	}
}

func formatPrice(d decimal.Decimal) string {
	return strings.Replace(d.StringFixed(2), ".", ",", 1)
}

func main() {
	e := echo.New()

	e.Use(middleware.RequestLogger())

	e.POST("/api/calculator", func(c *echo.Context) error {
		var cr CalculationRequest
		if err := c.Bind(&cr); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]any{"error": "Invalid request"})
		}
		if errs := cr.Validate(); len(errs) > 0 {
			return c.JSON(http.StatusBadRequest, map[string]any{"error": "Invalid data", "fields": errs})
		}
		return c.JSON(http.StatusOK, cr.Calculate())
	})

	if err := e.Start(":3000"); err != nil {
		e.Logger.Error("failed to start server", "error", err)
	}
}
