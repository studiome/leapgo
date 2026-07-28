package leapgo

import "math"

// Vec3 is a point or direction in Leap coordinate space.
//
// Positions are millimetres relative to the tracking origin: X positive toward
// the user's right, Y positive upward, Z positive toward the user.
type Vec3 struct {
	X, Y, Z float32
}

// Add returns v+u.
func (v Vec3) Add(u Vec3) Vec3 { return Vec3{v.X + u.X, v.Y + u.Y, v.Z + u.Z} }

// Sub returns v-u.
func (v Vec3) Sub(u Vec3) Vec3 { return Vec3{v.X - u.X, v.Y - u.Y, v.Z - u.Z} }

// Scale returns v scaled by s.
func (v Vec3) Scale(s float32) Vec3 { return Vec3{v.X * s, v.Y * s, v.Z * s} }

// Dot returns the dot product of v and u.
func (v Vec3) Dot(u Vec3) float32 { return v.X*u.X + v.Y*u.Y + v.Z*u.Z }

// Cross returns the cross product of v and u.
func (v Vec3) Cross(u Vec3) Vec3 {
	return Vec3{
		v.Y*u.Z - v.Z*u.Y,
		v.Z*u.X - v.X*u.Z,
		v.X*u.Y - v.Y*u.X,
	}
}

// Len returns the length of v, in millimetres.
func (v Vec3) Len() float32 { return float32(math.Sqrt(float64(v.Dot(v)))) }

// Distance returns the distance between v and u, in millimetres.
func (v Vec3) Distance(u Vec3) float32 { return v.Sub(u).Len() }

// Unit returns v scaled to unit length. A zero vector is returned unchanged
// rather than producing NaN.
func (v Vec3) Unit() Vec3 {
	n := v.Len()
	if n < 1e-9 {
		return Vec3{}
	}
	return v.Scale(1 / n)
}

// Quat is a rotation, stored as the four components of a unit quaternion.
type Quat struct {
	X, Y, Z, W float32
}

// Identity is the rotation that leaves a vector unchanged.
var Identity = Quat{0, 0, 0, 1}

// AxisAngle returns the rotation of angle radians about axis. The axis need not
// be normalised; a zero axis yields [Identity].
func AxisAngle(angle float32, axis Vec3) Quat {
	u := axis.Unit()
	if u == (Vec3{}) {
		return Identity
	}
	s, c := math.Sincos(float64(angle) / 2)
	return Quat{
		X: u.X * float32(s),
		Y: u.Y * float32(s),
		Z: u.Z * float32(s),
		W: float32(c),
	}
}

// RotationBetween returns the shortest rotation taking from to to.
//
// The answer is not unique when the two are antiparallel — every rotation of pi
// about an axis perpendicular to both works — so an arbitrary perpendicular axis
// is chosen rather than returning NaN.
func RotationBetween(from, to Vec3) Quat {
	f, t := from.Unit(), to.Unit()
	if f == (Vec3{}) || t == (Vec3{}) {
		return Identity
	}
	d := f.Dot(t)
	switch {
	case d > 1-1e-6:
		return Identity
	case d < -0.9999:
		// Antiparallel: any perpendicular axis will do. Cross with whichever
		// cardinal axis f is least aligned with, so the cross product is well
		// conditioned.
		seed := Vec3{1, 0, 0}
		if math.Abs(float64(f.X)) > 0.9 {
			seed = Vec3{0, 1, 0}
		}
		return AxisAngle(math.Pi, f.Cross(seed))
	}
	c := f.Cross(t)
	return Quat{c.X, c.Y, c.Z, 1 + d}.Unit()
}

// Mul returns the rotation that applies r first, then q.
func (q Quat) Mul(r Quat) Quat {
	return Quat{
		X: q.W*r.X + q.X*r.W + q.Y*r.Z - q.Z*r.Y,
		Y: q.W*r.Y - q.X*r.Z + q.Y*r.W + q.Z*r.X,
		Z: q.W*r.Z + q.X*r.Y - q.Y*r.X + q.Z*r.W,
		W: q.W*r.W - q.X*r.X - q.Y*r.Y - q.Z*r.Z,
	}
}

// Act returns v rotated by q.
func (q Quat) Act(v Vec3) Vec3 {
	u := Vec3{q.X, q.Y, q.Z}
	t := u.Cross(v).Scale(2)
	return v.Add(t.Scale(q.W)).Add(u.Cross(t))
}

// Conjugate returns the inverse rotation, for a unit quaternion.
func (q Quat) Conjugate() Quat { return Quat{-q.X, -q.Y, -q.Z, q.W} }

// Unit returns q scaled to unit length. A zero quaternion yields [Identity].
func (q Quat) Unit() Quat {
	n := float32(math.Sqrt(float64(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)))
	if n < 1e-9 {
		return Identity
	}
	return Quat{q.X / n, q.Y / n, q.Z / n, q.W / n}
}
