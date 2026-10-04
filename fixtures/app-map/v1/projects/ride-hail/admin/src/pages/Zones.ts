// Service zones: an invented screen of the ride-hail fixture.
import { Page, Text, Pressable } from "./ui";

export default function Zones() {
  return (
    <Page accessibilityLabel="Service zones">
      <Text>Service zones</Text>
      <Text>Where the service runs.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </Page>
  );
}
