package videophash

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/corona10/goimagehash"
	"github.com/disintegration/imaging"

	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/ffmpeg/transcoder"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
)

const (
	screenshotSize = 160
	columns        = 5
	rows           = 5
)

const (
	// fastSeekTimeout bounds a screenshot taken with fast (input) seek. A healthy
	// fast seek returns in well under a second.
	fastSeekTimeout = 60 * time.Second
	// accurateSeekBaseTimeout plus half the seek position bounds a screenshot
	// taken with accurate (output) seek, which decodes from the start of the
	// file. This assumes a decode speed of at least 2x.
	accurateSeekBaseTimeout = 60 * time.Second
)

// screenshotTimeout returns how long a single screenshot call at position t
// (in seconds) may take before it is killed.
func screenshotTimeout(t float64, slowSeek bool) time.Duration {
	if !slowSeek {
		return fastSeekTimeout
	}
	return accurateSeekBaseTimeout + time.Duration(t/2*float64(time.Second))
}

type screenshotFunc func(ctx context.Context, t float64, slowSeek bool) (image.Image, error)

// spriteGenerator grabs the screenshots for the phash sprite. screenshot and
// timeout are fields so tests can replace ffmpeg and shorten the timeouts.
type spriteGenerator struct {
	screenshot screenshotFunc
	timeout    func(t float64, slowSeek bool) time.Duration
}

// Generate computes the phash of videoFile. Cancelling ctx kills the running
// ffmpeg process and aborts generation.
func Generate(ctx context.Context, encoder *ffmpeg.FFMpeg, videoFile *models.VideoFile) (*uint64, error) {
	g := spriteGenerator{
		screenshot: func(ctx context.Context, t float64, slowSeek bool) (image.Image, error) {
			return generateSpriteScreenshot(ctx, encoder, videoFile.Path, t, slowSeek)
		},
		timeout: screenshotTimeout,
	}

	logger.Infof("[generator] generating phash sprite for %s", videoFile.Path)

	sprite, err := g.generateSprite(ctx, videoFile.Path, videoFile.Duration)
	if err != nil {
		return nil, err
	}

	hash, err := goimagehash.PerceptionHash(sprite)
	if err != nil {
		return nil, fmt.Errorf("computing phash from sprite: %w", err)
	}
	hashValue := hash.GetHash()
	return &hashValue, nil
}

func generateSpriteScreenshot(ctx context.Context, encoder *ffmpeg.FFMpeg, input string, t float64, slowSeek bool) (image.Image, error) {
	options := transcoder.ScreenshotOptions{
		Width:      screenshotSize,
		OutputPath: "-",
		OutputType: transcoder.ScreenshotOutputTypeBMP,
		SlowSeek:   slowSeek,
	}

	args := transcoder.ScreenshotTime(input, t, options)
	data, err := encoder.GenerateOutput(ctx, args, nil)
	if err != nil {
		return nil, err
	}

	reader := bytes.NewReader(data)

	img, _, err := image.Decode(reader)
	if err != nil {
		return nil, fmt.Errorf("decoding image: %w", err)
	}

	return img, nil
}

func combineImages(images []image.Image) image.Image {
	width := images[0].Bounds().Size().X
	height := images[0].Bounds().Size().Y
	canvasWidth := width * columns
	canvasHeight := height * rows
	montage := imaging.New(canvasWidth, canvasHeight, color.NRGBA{})
	for index := 0; index < len(images); index++ {
		x := width * (index % columns)
		y := height * int(math.Floor(float64(index)/float64(rows)))
		img := images[index]
		montage = imaging.Paste(montage, img, image.Pt(x, y))
	}

	return montage
}

// screenshotAt takes one screenshot with the given seek mode, killing ffmpeg
// once the timeout for that mode and position has passed.
func (g spriteGenerator) screenshotAt(ctx context.Context, index int, t float64, slowSeek bool) (image.Image, error) {
	timeout := g.timeout(t, slowSeek)
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	img, err := g.screenshot(callCtx, t, slowSeek)

	mode := "fast"
	if slowSeek {
		mode = "accurate"
	}
	logger.Debugf("[generator] phash screenshot %d/%d at %.3fs (%s seek) took %s", index+1, columns*rows, t, mode, time.Since(start).Round(time.Millisecond))

	if err != nil && ctx.Err() == nil && errors.Is(callCtx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("%s seek screenshot at %.3fs timed out after %s: %w", mode, t, timeout, err)
	}
	return img, err
}

func (g spriteGenerator) generateSprite(ctx context.Context, path string, duration float64) (image.Image, error) {
	// Generate sprite image offset by 5% on each end to avoid intro/outros
	chunkCount := columns * rows
	offset := 0.05 * duration
	stepSize := (0.9 * duration) / float64(chunkCount)
	var images []image.Image

	for i := 0; i < chunkCount; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		t := offset + (float64(i) * stepSize)

		img, err := g.screenshotAt(ctx, i, t, false)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}

			// Retry only this screenshot with accurate seek. The next one tries
			// fast seek again: accurate seek decodes from the start of the
			// file, so using it for every remaining screenshot can take very
			// long on large files.
			logger.Warnf("[generator] fast phash screenshot seek failed for %s at %.3fs, retrying with accurate seek: %v", path, t, err)
			img, err = g.screenshotAt(ctx, i, t, true)
		}
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			return nil, fmt.Errorf("generating sprite screenshot: %w", err)
		}

		images = append(images, img)
	}

	// Combine all of the thumbnails into a sprite image
	if len(images) == 0 {
		return nil, fmt.Errorf("images slice is empty, failed to generate phash sprite for %s", path)
	}

	return combineImages(images), nil
}
