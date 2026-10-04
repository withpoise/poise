// Application: an invented screen of the ride-hail fixture.
import { Page, Text, Pressable } from "./ui";

export default function Application() {
  return (
    <Page accessibilityLabel="Application">
      <Text>Application</Text>
      <Text>One application with its documents.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </Page>
  );
}
