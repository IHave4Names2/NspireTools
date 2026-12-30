// Catch the falling stars. Arrows move, Esc ends the game.
// Everything the calculator can do is listed under Help.

int main() {
    int x = 140, starX = 100, starY = 0, speed = 3;
    int score = 0, lives = 3, best = 0;

    load(&best, sizeof(best));

    while (lives > 0 && !key(ESC)) {
        if (key(LEFT)  && x > 0)          x -= 6;
        if (key(RIGHT) && x < WIDTH - 40) x += 6;

        starY += speed;
        if (starY > 215 && starY < 230 && starX > x - 8 && starX < x + 48) {
            score++;
            if (score % 5 == 0) speed++;
            starY = 0;
            starX = randint(10, WIDTH - 10);
        }
        if (starY > HEIGHT) {
            lives--;
            starY = 0;
            starX = randint(10, WIDTH - 10);
        }

        clear(NAVY);
        disc(starX, starY, 7, YELLOW);
        fill(x, 222, 40, 8, WHITE);
        textf(5, 5, WHITE, "Score %d   Lives %d   Best %d", score, lives, best);
        frame(16);                       // show the picture, 60 times a second
    }

    if (score > best) {
        best = score;
        save(&best, sizeof(best));       // remembered for next time
    }
    bigtext(70, 100, "GAME OVER", RED, 3);
    getkey();
    return 0;
}
