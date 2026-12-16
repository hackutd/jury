package database

import (
	"context"
	"server/models"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	mongoOptions "go.mongodb.org/mongo-driver/mongo/options"
)

// optionsId is a fixed _id for the single options document. Without it, two
// concurrent first requests could each insert a document, leaving duplicates
// for every later FindOne/UpdateOne to pick between.
var optionsId = primitive.ObjectID{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}

// GetOptions gets the options from the database. Fields missing from older
// documents keep the defaults from NewOptions, and nil slices/maps are
// normalized so they encode as arrays/objects instead of null.
func GetOptions(db *mongo.Database, ctx context.Context) (*models.Options, error) {
	collection := db.Collection("options")

	options := models.NewOptions()
	err := collection.FindOne(ctx, gin.H{}).Decode(options)
	if err == mongo.ErrNoDocuments {
		// Use a fixed _id so concurrent first requests upsert the same document
		options.Id = optionsId
		_, err = collection.ReplaceOne(
			ctx,
			gin.H{"_id": options.Id},
			options,
			mongoOptions.Replace().SetUpsert(true),
		)
		return options, err
	}
	if err != nil {
		return options, err
	}

	normalizeOptions(options)
	return options, nil
}

// normalizeOptions replaces nil slices and maps with empty values so the
// settings page can call .join on them without crashing.
func normalizeOptions(options *models.Options) {
	if options.Tracks == nil {
		options.Tracks = []string{}
	}
	if options.TrackViews == nil {
		options.TrackViews = []int64{}
	}
	if options.GroupSizes == nil {
		options.GroupSizes = []int64{}
	}
	if options.GroupNames == nil {
		options.GroupNames = []string{}
	}
	if options.IgnoreTracks == nil {
		options.IgnoreTracks = []string{}
	}
	if options.TrackQRCodes == nil {
		options.TrackQRCodes = make(map[string]string)
	}
}

// EnsureOptionsDefaults stores defaults for fields that are missing.
// Does not touch existing values (this will help schema migrations).
func EnsureOptionsDefaults(db *mongo.Database) error {
	collection := db.Collection("options")
	ctx := context.Background()

	var stored bson.M
	err := collection.FindOne(ctx, gin.H{}).Decode(&stored)
	if err == mongo.ErrNoDocuments {
		options := models.NewOptions()
		options.Id = optionsId
		_, err = collection.ReplaceOne(
			ctx,
			gin.H{"_id": options.Id},
			options,
			mongoOptions.Replace().SetUpsert(true),
		)
		return err
	}
	if err != nil {
		return err
	}

	// Marshal the defaults so this stays in sync with NewOptions
	rawDefaults, err := bson.Marshal(models.NewOptions())
	if err != nil {
		return err
	}
	var defaultFields bson.M
	if err := bson.Unmarshal(rawDefaults, &defaultFields); err != nil {
		return err
	}
	delete(defaultFields, "_id")

	update := gin.H{}
	for field, value := range defaultFields {
		storedValue, exists := stored[field]
		if !exists || storedValue == nil {
			update[field] = value
		}
	}

	if len(update) == 0 {
		return nil
	}

	_, err = collection.UpdateOne(ctx, gin.H{}, gin.H{"$set": update})
	return err
}

// UpdateOptions updates the options in the database
func UpdateOptions(db *mongo.Database, ctx context.Context, options *models.OptionalOptions) error {
	update := gin.H{}

	if options.JudgingTimer != nil {
		update["judging_timer"] = *options.JudgingTimer
	}
	if options.MinViews != nil {
		update["min_views"] = *options.MinViews
	}
	if options.ClockSync != nil {
		update["clock_sync"] = *options.ClockSync
	}
	if options.Deliberation != nil {
		update["deliberation"] = *options.Deliberation
	}
	if options.JudgeTracks != nil {
		update["judge_tracks"] = *options.JudgeTracks
	}
	if options.Tracks != nil {
		update["tracks"] = *options.Tracks
	}
	if options.TrackViews != nil {
		update["track_views"] = *options.TrackViews
	}
	if options.MultiGroup != nil {
		update["multi_group"] = *options.MultiGroup
	}
	if options.NumGroups != nil {
		update["num_groups"] = *options.NumGroups
	}
	if options.GroupSizes != nil {
		update["group_sizes"] = *options.GroupSizes
	}
	if options.SwitchingMode != nil {
		update["switching_mode"] = *options.SwitchingMode
	}
	if options.AutoSwitchProp != nil {
		update["auto_switch_prop"] = *options.AutoSwitchProp
	}
	if options.GroupNames != nil {
		update["group_names"] = *options.GroupNames
	}
	if options.IgnoreTracks != nil {
		update["ignore_tracks"] = *options.IgnoreTracks
	}
	if options.MaxReqPerMin != nil {
		update["max_req_per_min"] = *options.MaxReqPerMin
	}
	if options.BlockReqs != nil {
		update["block_reqs"] = *options.BlockReqs
	}

	// An empty $set is invalid on older MongoDB versions
	if len(update) == 0 {
		return nil
	}

	_, err := db.Collection("options").UpdateOne(ctx, gin.H{}, gin.H{"$set": update})
	return err
}

// UpdateClockConditional updates the clock in the database if clock sync is enabled
func UpdateClockConditional(db *mongo.Database, ctx context.Context, clock *models.ClockState) error {
	// Get options
	options, err := GetOptions(db, ctx)
	if err != nil {
		return err
	}

	// If clock sync is not enabled, don't sync the clock
	if !options.ClockSync {
		return nil
	}

	_, err = db.Collection("options").UpdateOne(ctx, gin.H{}, gin.H{"$set": gin.H{"clock": clock}})
	return err
}

// UpdateClock updates the clock in the database
func UpdateClock(db *mongo.Database, clock *models.ClockState) error {
	_, err := db.Collection("options").UpdateOne(context.Background(), gin.H{}, gin.H{"$set": gin.H{"clock": clock}})
	return err
}

// UpdateNumGroups will update the number of groups and resize the group sizes if necessary
func UpdateNumGroups(db *mongo.Database, numGroups int64) error {
	return WithTransaction(db, func(sc mongo.SessionContext) error {
		// Get options
		options, err := GetOptions(db, sc)
		if err != nil {
			return err
		}

		// Resize group sizes if necessary
		if numGroups < options.NumGroups {
			options.GroupSizes = options.GroupSizes[:numGroups]
		} else if numGroups > options.NumGroups {
			for i := options.NumGroups; i < numGroups; i++ {
				options.GroupSizes = append(options.GroupSizes, 30)
			}
		}

		// Reassign group numbers to all projects
		if err = ReassignAllGroupNums(db, sc, options); err != nil {
			return err
		}

		// Update options
		return UpdateOptions(db, sc, &models.OptionalOptions{NumGroups: &numGroups, GroupSizes: &options.GroupSizes})
	})
}

func UpdateGroupSizes(db *mongo.Database, groupSizes []int64) error {
	return WithTransaction(db, func(sc mongo.SessionContext) error {
		// Get options
		options, err := GetOptions(db, sc)
		if err != nil {
			return err
		}

		// If group sizes did not change, do nothing
		if len(groupSizes) == len(options.GroupSizes) {
			same := true
			for i := range groupSizes {
				if groupSizes[i] != options.GroupSizes[i] {
					same = false
					break
				}
			}
			if same {
				return nil
			}
		}

		// Reassign group numbers to all projects
		options.GroupSizes = groupSizes
		if err = ReassignAllGroupNums(db, sc, options); err != nil {
			return err
		}

		// Update options
		return UpdateOptions(db, sc, &models.OptionalOptions{GroupSizes: &groupSizes})
	})
}

// IncrementManualSwitches increments the manual switches in the database
func IncrementManualSwitches(db *mongo.Database, ctx context.Context) error {
	_, err := db.Collection("options").UpdateOne(ctx, gin.H{}, gin.H{"$inc": gin.H{"manual_switches": 1}})
	return err
}

// UpdateQRCode updates the QR code in the database
func UpdateQRCode(db *mongo.Database, ctx context.Context, qrCode string) error {
	_, err := db.Collection("options").UpdateOne(ctx, gin.H{}, gin.H{"$set": gin.H{"qr_code": qrCode}})
	return err
}

// UpdateTrackQRCode updates the QR code for a track in the database
func UpdateTrackQRCode(db *mongo.Database, ctx context.Context, track string, qrCode string) error {
	return WithTransaction(db, func(sc mongo.SessionContext) error {
		options, err := GetOptions(db, sc)
		if err != nil {
			return err
		}
		options.TrackQRCodes[track] = qrCode
		_, err = db.Collection("options").UpdateOne(sc, gin.H{}, gin.H{"$set": gin.H{"track_qr_codes": options.TrackQRCodes}})
		return err
	})
}

// UpdateDeliberation updates the deliberation in the database
func UpdateDeliberation(db *mongo.Database, ctx context.Context, deliberation bool) error {
	_, err := db.Collection("options").UpdateOne(ctx, gin.H{}, gin.H{"$set": gin.H{"deliberation": deliberation}})
	return err
}
