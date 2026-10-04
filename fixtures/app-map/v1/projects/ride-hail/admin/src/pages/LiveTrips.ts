// Live trips: an invented screen of the ride-hail fixture.
import { Page, Text, Pressable } from "./ui";

export default function LiveTrips() {
  return (
    <Page accessibilityLabel="Live trips">
      <Text>Live trips</Text>
      <Text>Trips that are running now.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </Page>
  );
}
