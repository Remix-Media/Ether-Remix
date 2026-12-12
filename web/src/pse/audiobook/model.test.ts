import { expect, it } from "vitest";
import { resumeOffset, globalPosition, clock, type AudioState } from "./model";
const state: AudioState = {
  revision: 1,
  part: 1,
  position: 45,
  globalPosition: 145,
  speed: 1.25,
  updated: 1000,
  bookmarks: [],
};
it("rewinds according to pause duration without negative positions", () => {
  expect(resumeOffset(state, 2000)).toBe(45);
  expect(resumeOffset(state, 32000)).toBe(35);
  expect(resumeOffset(state, 4000000)).toBe(15);
  expect(resumeOffset({ ...state, position: 5 }, 4000000)).toBe(0);
  expect(resumeOffset(state, 4000000, false)).toBe(45);
});
it("keeps global positions honest when chapter durations are unknown", () => {
  expect(
    globalPosition(
      [
        { name: "1", duration: 100 },
        { name: "2", duration: 50 },
      ],
      1,
      15,
    ),
  ).toBe(115);
  expect(
    globalPosition(
      [
        { name: "1", duration: 0 },
        { name: "2", duration: 50 },
      ],
      1,
      15,
    ),
  ).toBeNull();
  expect(clock(3661)).toBe("01:01:01");
});
