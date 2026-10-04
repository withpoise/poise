// Applications: an invented screen of the ride-hail fixture.
import { Page, Text, Pressable } from "./ui";

export default function Applications() {
  return (
    <Page accessibilityLabel="Applications">
      <Text>Applications</Text>
      <Text>Driver applications waiting for a decision.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </Page>
  );
}
