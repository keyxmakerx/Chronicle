package calendar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// The wizard's Generate step can give a new calendar its first year of
// weather. The export shape has no place for days of weather, so the browser
// posts them beside the calendar, as it does a hidden moon's reveals, and
// they are checked the same way: against the calendar they came with before
// Review, again when it is created, and only then written through the
// weather service.

// maxFirstYearSize bounds the posted weather; a 1000-day year is about
// 350 KB.
const maxFirstYearSize = 768 * 1024

// ImportFirstYear is a generated first year's climate and its days.
type ImportFirstYear struct {
	Climate string            `json:"climate"`
	Days    []DayWeatherInput `json:"days"`
}

// parseFirstYear reads the Generate step's weather field. A blank field is
// no weather.
func parseFirstYear(raw string) (*ImportFirstYear, error) {
	if raw == "" {
		return nil, nil
	}
	if len(raw) > maxFirstYearSize {
		return nil, apperror.NewBadRequest("the first year's weather is too large")
	}
	var fy ImportFirstYear
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&fy); err != nil {
		return nil, apperror.NewBadRequest("the first year's weather couldn't be read")
	}
	return &fy, nil
}

// validateFirstYear checks the weather against the import it came with and
// marks every day as generated, so a later fill may replace it.
func validateFirstYear(ir *ImportResult) error {
	fy := ir.FirstYear
	if fy == nil {
		return nil
	}
	if len(fy.Days) > maxDayWeatherBatch {
		return apperror.NewBadRequest(fmt.Sprintf("at most %d days can be set at once", maxDayWeatherBatch))
	}
	if err := validateWeatherSettings(WeatherSettings{Climate: fy.Climate, ForecastDays: DefaultForecastDays}); err != nil {
		return err
	}
	for i := range fy.Days {
		fy.Days[i].Source = WeatherSourceGenerated
	}
	return checkDayWeather(importGeometry(ir), fy.Days)
}

// errFirstYearNotAdded says the calendar was saved but its weather was not.
var errFirstYearNotAdded = errors.New("calendar saved, first year's weather not added")

// applyFirstYear writes a just-created calendar's climate and days. The
// weather was checked before the calendar was made, so a failure is a
// storage fault: the calendar stays and the caller tells the owner.
func applyFirstYear(ctx context.Context, svc CalendarService, campaignID string, cal *Calendar, fy *ImportFirstYear) error {
	if fy == nil || len(fy.Days) == 0 {
		return nil
	}
	set, err := svc.GetWeatherSettings(ctx, cal.ID, campaignID, permissions.SystemViewer(int(permissions.RoleOwner)))
	if err != nil {
		return fmt.Errorf("%w: %v", errFirstYearNotAdded, err)
	}
	set.Climate = fy.Climate
	if err := svc.SetWeatherSettings(ctx, cal.ID, campaignID, *set); err != nil {
		return fmt.Errorf("%w: %v", errFirstYearNotAdded, err)
	}
	if err := svc.SetDayWeather(ctx, cal.ID, campaignID, fy.Days); err != nil {
		return fmt.Errorf("%w: %v", errFirstYearNotAdded, err)
	}
	return nil
}
