// Runs once, before the test workers start, which is the only moment a time
// zone set here reaches them. The streak counts days in the person's own time
// zone (src/ui/streak.js), so its tests run in Paris whatever the machine's
// zone is, and a day boundary that only shows away from UTC is tested.
module.exports = async () => {
  process.env.TZ = "Europe/Paris";
};
