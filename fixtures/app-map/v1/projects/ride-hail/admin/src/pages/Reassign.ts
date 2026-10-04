// Reassign driver: an invented screen of the ride-hail fixture.
import { Page, Text, Pressable } from "./ui";

export default function Reassign() {
  return (
    <Page accessibilityLabel="Reassign driver">
      <Text>Reassign driver</Text>
      <Text>Hand the trip to another driver.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </Page>
  );
}
