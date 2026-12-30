// Meteors in C++. Arrows move, Enter or the middle of the touchpad fires, Esc ends the game.
// Built with GCC: classes, templates, real 64-bit doubles and the standard library all work.

#include <algorithm>
#include <vector>
#include <nspiretools.h>

struct Vec { double x, y; };
static Vec operator+(Vec a, Vec b) { return {a.x + b.x, a.y + b.y}; }

class Thing {
public:
    Vec at, speed;
    int size;
    bool gone = false;

    Thing(Vec at, Vec speed, int size) : at(at), speed(speed), size(size) {}
    virtual ~Thing() {}
    virtual void draw() const = 0;
    virtual void move() { at = at + speed; }

    bool touches(const Thing &o) const {
        double dx = at.x - o.at.x, dy = at.y - o.at.y, r = size + o.size;
        return dx * dx + dy * dy < r * r;
    }
};

class Meteor : public Thing {
public:
    Meteor() : Thing({(double)randint(10, WIDTH - 10), -12.0}, {randint(-10, 10) / 12.0, randint(10, 26) / 10.0}, randint(5, 13)) {}
    void draw() const override {
        disc((int)at.x, (int)at.y, size, BROWN);
        disc((int)at.x - size / 3, (int)at.y - size / 3, size / 3, ORANGE);
    }
};

class Shot : public Thing {
public:
    explicit Shot(Vec from) : Thing(from, {0, -6}, 2) {}
    void draw() const override { fill((int)at.x - 1, (int)at.y - 5, 3, 8, YELLOW); }
};

// moves and draws a list, and forgets what has left the screen
template <class T> void step(std::vector<T> &all) {
    for (size_t i = 0; i < all.size();) {
        all[i].move();
        if (all[i].gone || all[i].at.y < -20 || all[i].at.y > HEIGHT + 20) {
            all[i] = all.back();
            all.pop_back();
        } else {
            all[i++].draw();
        }
    }
}

int main() {
    std::vector<Meteor> meteors;
    std::vector<Shot> shots;
    double x = WIDTH / 2, speed = 0;
    int lives = 3, wait = 0, pause = 0;
    int score = 0, best = 0;

    load(&best, sizeof best);
    while (lives > 0 && !key(ESC)) {
        clear(NAVY);
        if (key(LEFT)) speed -= 0.7;
        if (key(RIGHT)) speed += 0.7;
        speed *= 0.88;
        x = fmin(fmax(x + speed, 12), WIDTH - 12);

        if (key(ENTER) && pause-- <= 0) {
            shots.push_back(Shot({x, 210}));
            pause = 9;
        }
        if (wait-- <= 0) {
            meteors.push_back(Meteor());
            wait = std::max(8, 40 - score / 100);
        }
        for (Meteor &m : meteors) {
            for (Shot &s : shots)
                if (!s.gone && !m.gone && m.touches(s)) {
                    m.gone = s.gone = true;
                    score += 25 - m.size;
                }
            if (!m.gone && m.at.y > 205 && fabs(m.at.x - x) < m.size + 10) {
                m.gone = true;
                lives--;
            }
        }
        step(meteors);
        step(shots);

        fill((int)x - 10, 218, 21, 8, SKY);
        fill((int)x - 2, 210, 5, 8, WHITE);
        textf(5, 5, WHITE, "Score %d   Lives %d   Best %d", score, lives, best);
        frame(16);
    }
    if (score > best) save(&score, sizeof score);
    bigtext(70, 100, "GAME OVER", RED, 3);
    getkey();
    return 0;
}
