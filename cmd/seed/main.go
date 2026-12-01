package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	mathrand "math/rand/v2"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"quickquiz/internal/auth"
	"quickquiz/internal/service"
)

const email = "demo@quickquiz.example"
const password = "DemoQuiz2026!"

func main() {
	if os.Getenv("APP_ENV") != "development" {
		log.Fatal("seed requires APP_ENV=development")
	}
	if os.Getenv("DATABASE_URL") == "" {
		log.Fatal("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	hash, err := auth.HashPassword(password)
	if err != nil {
		log.Fatal(err)
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return seed(ctx, tx, hash)
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Demo teacher: %s / %s\n", email, password)
}

func seed(ctx context.Context, tx pgx.Tx, hash string) error {
	if _, err := tx.Exec(ctx, "DELETE FROM users WHERE email=$1", email); err != nil {
		return err
	}
	var owner int64
	if err := tx.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES($1,$2) RETURNING id", email, hash).Scan(&owner); err != nil {
		return err
	}
	random := mathrand.New(mathrand.NewPCG(7, 2026))
	for classIndex, className := range []string{"Mathematics · کلاس ریاضی", "Science · کلاس علوم"} {
		var classID int64
		if err := tx.QueryRow(ctx, "INSERT INTO classes(owner_id,name) VALUES($1,$2) RETURNING id", owner, className).Scan(&classID); err != nil {
			return err
		}
		for quizIndex := 0; quizIndex < 2; quizIndex++ {
			title := []string{"Arithmetic practice", "Number patterns", "Everyday science", "Science review"}[classIndex*2+quizIndex]
			var quizID int64
			if err := tx.QueryRow(ctx, "INSERT INTO quizzes(owner_id,class_id,title) VALUES($1,$2,$3) RETURNING id", owner, classID, title).Scan(&quizID); err != nil {
				return err
			}
			questionIDs := make([]int64, 10)
			for index := range questionIDs {
				var prompt string
				var options []string
				if classIndex == 0 {
					left, right := index+quizIndex+2, index+3
					prompt = fmt.Sprintf("%d × %d = ?", left, right)
					options = []string{fmt.Sprint(left * right), fmt.Sprint(left*right + 2), fmt.Sprint(left + right), fmt.Sprint(left*right - 1)}
				} else {
					item := scienceQuestions[index]
					prompt, options = item[0], item[1:]
				}
				encoded, _ := json.Marshal(options)
				if err := tx.QueryRow(ctx, "INSERT INTO questions(quiz_id,position,kind,prompt,options,correct,points) VALUES($1,$2,'single_choice',$3,$4::jsonb,'0'::jsonb,1) RETURNING id", quizID, index, prompt, string(encoded)).Scan(&questionIDs[index]); err != nil {
					return err
				}
			}
			for run := 0; run < 3; run++ {
				start := time.Now().UTC().AddDate(0, 0, -30+quizIndex*10+run*3)
				if err := seedExam(ctx, tx, random, quizID, title, start, questionIDs, classIndex, run); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

var scienceQuestions = [][]string{
	{"Which planet is closest to the Sun?", "Mercury", "Earth", "Mars", "Neptune"},
	{"What is water at 0°C normally?", "Ice", "Steam", "Oxygen", "Salt"},
	{"Which organ pumps blood?", "Heart", "Lungs", "Liver", "Brain"},
	{"What gas do plants absorb during photosynthesis?", "Carbon dioxide", "Helium", "Hydrogen", "Neon"},
	{"Which force pulls objects toward Earth?", "Gravity", "Friction", "Magnetism", "Sound"},
	{"Which is a renewable energy source?", "Sunlight", "Coal", "Oil", "Natural gas"},
	{"What is the basic unit of life?", "Cell", "Atom", "Rock", "Planet"},
	{"Which material conducts electricity well?", "Copper", "Wood", "Glass", "Rubber"},
	{"What causes day and night?", "Earth's rotation", "Rain", "Ocean tides", "The Moon's shadow"},
	{"Which state of matter fills its container?", "Gas", "Solid", "Ice", "Metal"},
}

func seedExam(ctx context.Context, tx pgx.Tx, random *mathrand.Rand, quizID int64, title string, start time.Time, questions []int64, classIndex, run int) error {
	var codeBytes [6]byte
	if _, err := rand.Read(codeBytes[:]); err != nil {
		return err
	}
	alphabet := "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	for index, value := range codeBytes {
		codeBytes[index] = alphabet[int(value)%len(alphabet)]
	}
	var examID int64
	entryEnd := start.Add(15 * time.Minute)
	release := entryEnd.Add(5 * time.Minute)
	if err := tx.QueryRow(ctx, "INSERT INTO sessions(quiz_id,join_code,entry_window_sec,duration_sec,starts_at,status,quiz_title,entry_ends_at,released_at) VALUES($1,$2,900,300,$3,'closed',$4,$5,$6) RETURNING id", quizID, string(codeBytes[:]), start, title, entryEnd, release).Scan(&examID); err != nil {
		return err
	}
	firstNames := []string{"آرمان", "سارا", "نیما", "مریم", "علی", "نازنین", "کیان", "هستی"}
	lastNames := []string{"احمدی", "رضایی", "کریمی", "محمدی", "حسینی"}
	for index := 0; index < 35; index++ {
		if (index+run)%13 == 0 {
			continue
		}
		first, last := firstNames[index%len(firstNames)], lastNames[index/len(firstNames)]
		var studentID *string
		if index%4 != 0 {
			id := fmt.Sprintf("DEMO-%d-%03d", classIndex+1, index+1)
			studentID = &id
		}
		var token [32]byte
		if _, err := rand.Read(token[:]); err != nil {
			return err
		}
		status := "submitted"
		var started, deadline, submitted *time.Time
		score, maximum := 0, len(questions)
		choices := make([]int, len(questions))
		if (index+run)%17 == 0 {
			status, maximum = "did_not_start", 0
		} else {
			begin := start.Add(time.Duration(index%10) * time.Minute)
			end := begin.Add(5 * time.Minute)
			finish := begin.Add(time.Duration(120+random.IntN(170)) * time.Second)
			started, deadline, submitted = &begin, &end, &finish
			for questionIndex := range choices {
				probability := .42 + float64(index%9)*.055 + float64(run)*.025 - float64(questionIndex)*.018
				if random.Float64() < probability {
					score++
				} else if random.Float64() < .15 {
					choices[questionIndex] = -1
				} else {
					choices[questionIndex] = 1 + random.IntN(3)
				}
			}
		}
		var participantID int64
		if err := tx.QueryRow(ctx, "INSERT INTO participants(session_id,first_name,last_name,student_id,token_hash,shuffle_seed,normalized_name,normalized_student_id,status,started_at,deadline,submitted_at,score,max_score,finalized_at) VALUES($1,$2,$3,$4,$5,$6,$7,lower($4),$8,$9,$10,$11,$12,$13,$14) RETURNING id", examID, first, last, studentID, token[:], random.Int64(), service.NormalizeStudent(first+" "+last), status, started, deadline, submitted, score, maximum, release).Scan(&participantID); err != nil {
			return err
		}
		if status != "submitted" {
			continue
		}
		for index, choice := range choices {
			if choice < 0 {
				continue
			}
			response := fmt.Sprintf(`{"option_id":"q%d-o%d"}`, questions[index], choice)
			if _, err := tx.Exec(ctx, "INSERT INTO answers(participant_id,question_id,response,is_correct,answered_at) VALUES($1,$2,$3::jsonb,$4,$5)", participantID, questions[index], response, choice == 0, submitted); err != nil {
				return err
			}
		}
	}
	return nil
}
