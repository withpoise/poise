// Trip: an invented screen of the ride-hail fixture.
import { Page, Text, Pressable } from "./ui";

export default function Trip() {
  return (
    <Page accessibilityLabel="Trip">
      <Text>Trip</Text>
      <Text>One live trip in detail.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </Page>
  );
}
