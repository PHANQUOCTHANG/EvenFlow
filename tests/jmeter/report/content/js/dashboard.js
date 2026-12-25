/*
   Licensed to the Apache Software Foundation (ASF) under one or more
   contributor license agreements.  See the NOTICE file distributed with
   this work for additional information regarding copyright ownership.
   The ASF licenses this file to You under the Apache License, Version 2.0
   (the "License"); you may not use this file except in compliance with
   the License.  You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
*/
var showControllersOnly = false;
var seriesFilter = "";
var filtersOnlySampleSeries = true;

/*
 * Add header in statistics table to group metrics by category
 * format
 *
 */
function summaryTableHeader(header) {
    var newRow = header.insertRow(-1);
    newRow.className = "tablesorter-no-sort";
    var cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 1;
    cell.innerHTML = "Requests";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 3;
    cell.innerHTML = "Executions";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 7;
    cell.innerHTML = "Response Times (ms)";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 1;
    cell.innerHTML = "Throughput";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 2;
    cell.innerHTML = "Network (KB/sec)";
    newRow.appendChild(cell);
}

/*
 * Populates the table identified by id parameter with the specified data and
 * format
 *
 */
function createTable(table, info, formatter, defaultSorts, seriesIndex, headerCreator) {
    var tableRef = table[0];

    // Create header and populate it with data.titles array
    var header = tableRef.createTHead();

    // Call callback is available
    if(headerCreator) {
        headerCreator(header);
    }

    var newRow = header.insertRow(-1);
    for (var index = 0; index < info.titles.length; index++) {
        var cell = document.createElement('th');
        cell.innerHTML = info.titles[index];
        newRow.appendChild(cell);
    }

    var tBody;

    // Create overall body if defined
    if(info.overall){
        tBody = document.createElement('tbody');
        tBody.className = "tablesorter-no-sort";
        tableRef.appendChild(tBody);
        var newRow = tBody.insertRow(-1);
        var data = info.overall.data;
        for(var index=0;index < data.length; index++){
            var cell = newRow.insertCell(-1);
            cell.innerHTML = formatter ? formatter(index, data[index]): data[index];
        }
    }

    // Create regular body
    tBody = document.createElement('tbody');
    tableRef.appendChild(tBody);

    var regexp;
    if(seriesFilter) {
        regexp = new RegExp(seriesFilter, 'i');
    }
    // Populate body with data.items array
    for(var index=0; index < info.items.length; index++){
        var item = info.items[index];
        if((!regexp || filtersOnlySampleSeries && !info.supportsControllersDiscrimination || regexp.test(item.data[seriesIndex]))
                &&
                (!showControllersOnly || !info.supportsControllersDiscrimination || item.isController)){
            if(item.data.length > 0) {
                var newRow = tBody.insertRow(-1);
                for(var col=0; col < item.data.length; col++){
                    var cell = newRow.insertCell(-1);
                    cell.innerHTML = formatter ? formatter(col, item.data[col]) : item.data[col];
                }
            }
        }
    }

    // Add support of columns sort
    table.tablesorter({sortList : defaultSorts});
}

$(document).ready(function() {

    // Customize table sorter default options
    $.extend( $.tablesorter.defaults, {
        theme: 'blue',
        cssInfoBlock: "tablesorter-no-sort",
        widthFixed: true,
        widgets: ['zebra']
    });

    var data = {"OkPercent": 100.0, "KoPercent": 0.0};
    var dataset = [
        {
            "label" : "FAIL",
            "data" : data.KoPercent,
            "color" : "#FF6347"
        },
        {
            "label" : "PASS",
            "data" : data.OkPercent,
            "color" : "#9ACD32"
        }];
    $.plot($("#flot-requests-summary"), dataset, {
        series : {
            pie : {
                show : true,
                radius : 1,
                label : {
                    show : true,
                    radius : 3 / 4,
                    formatter : function(label, series) {
                        return '<div style="font-size:8pt;text-align:center;padding:2px;color:white;">'
                            + label
                            + '<br/>'
                            + Math.round10(series.percent, -2)
                            + '%</div>';
                    },
                    background : {
                        opacity : 0.5,
                        color : '#000'
                    }
                }
            }
        },
        legend : {
            show : true
        }
    });

    // Creates APDEX table
    createTable($("#apdexTable"), {"supportsControllersDiscrimination": true, "overall": {"data": [0.9974554707379135, 500, 1500, "Total"], "isController": false}, "titles": ["Apdex", "T (Toleration threshold)", "F (Frustration threshold)", "Label"], "items": [{"data": [1.0, 500, 1500, "0.2 setup: gateway healthz"], "isController": false}, {"data": [1.0, 500, 1500, "3.0 queue join (buyer)"], "isController": false}, {"data": [1.0, 500, 1500, "4.1 AI ask (quota_exceeded 200 - expected per-user limit)"], "isController": false}, {"data": [1.0, 500, 1500, "3.1 hold"], "isController": false}, {"data": [1.0, 500, 1500, "3.4 payment create"], "isController": false}, {"data": [1.0, 500, 1500, "4.2 AI result poll"], "isController": false}, {"data": [1.0, 500, 1500, "5.1 invariants: holds_ok <= quota, idem_mismatch == 0, ai_429 == 0"], "isController": false}, {"data": [1.0, 500, 1500, "2.1 queue join (waiter)"], "isController": false}, {"data": [0.0, 500, 1500, "0.1 setup: guard target + JWT fixture self-test"], "isController": false}, {"data": [1.0, 500, 1500, "3.0 queue status (buyer)"], "isController": false}, {"data": [1.0, 500, 1500, "3.2 hold replay (same Idempotency-Key)"], "isController": false}, {"data": [1.0, 500, 1500, "3.6 sandbox webhook"], "isController": false}, {"data": [1.0, 500, 1500, "3.7 order (await ISSUED)"], "isController": false}, {"data": [1.0, 500, 1500, "3.8 checkout verdict: ISSUED"], "isController": false}, {"data": [1.0, 500, 1500, "3.3 order (amount)"], "isController": false}, {"data": [1.0, 500, 1500, "3.5 payment replay (same Idempotency-Key)"], "isController": false}, {"data": [1.0, 500, 1500, "2.2 queue status (poll)"], "isController": false}, {"data": [1.0, 500, 1500, "4.1 AI ask"], "isController": false}, {"data": [1.0, 500, 1500, "1.1 queue join (spike)"], "isController": false}, {"data": [1.0, 500, 1500, "0.3 setup: availability (ticket type)"], "isController": false}]}, function(index, item){
        switch(index){
            case 0:
                item = item.toFixed(3);
                break;
            case 1:
            case 2:
                item = formatDuration(item);
                break;
        }
        return item;
    }, [[0, 0]], 3);

    // Create statistics table
    createTable($("#statisticsTable"), {"supportsControllersDiscrimination": true, "overall": {"data": ["Total", 393, 0, 0.0, 15.76844783715014, 0, 3207, 5.0, 13.0, 19.0, 50.06, 5.484996510816469, 2.326372230460572, 5.19216405704815], "isController": false}, "titles": ["Label", "#Samples", "FAIL", "Error %", "Average", "Min", "Max", "Median", "90th pct", "95th pct", "99th pct", "Transactions/s", "Received", "Sent"], "items": [{"data": ["0.2 setup: gateway healthz", 1, 0, 0.0, 79.0, 79, 79, 79.0, 79.0, 79.0, 79.0, 12.658227848101266, 2.101463607594937, 3.1398338607594938], "isController": false}, {"data": ["3.0 queue join (buyer)", 5, 0, 0.0, 19.0, 10, 48, 12.0, 48.0, 48.0, 48.0, 1.4564520827264782, 0.939013344742208, 1.431419312554617], "isController": false}, {"data": ["4.1 AI ask (quota_exceeded 200 - expected per-user limit)", 10, 0, 0.0, 5.300000000000001, 4, 6, 5.0, 6.0, 6.0, 6.0, 2.678093197643278, 6.742308851098018, 2.1299209962506693], "isController": false}, {"data": ["3.1 hold", 5, 0, 0.0, 23.4, 20, 28, 22.0, 28.0, 28.0, 28.0, 1.779359430604982, 0.6912394350533808, 2.161296152135231], "isController": false}, {"data": ["3.4 payment create", 5, 0, 0.0, 15.4, 12, 19, 15.0, 19.0, 19.0, 19.0, 1.876172607879925, 1.2726459896810507, 1.9666832786116322], "isController": false}, {"data": ["4.2 AI result poll", 50, 0, 0.0, 5.580000000000002, 4, 11, 5.0, 6.0, 8.899999999999991, 11.0, 2.5258903763576663, 1.0589992738065168, 1.8075903005809546], "isController": false}, {"data": ["5.1 invariants: holds_ok <= quota, idem_mismatch == 0, ai_429 == 0", 1, 0, 0.0, 37.0, 37, 37, 37.0, 37.0, 37.0, 37.0, 27.027027027027028, 1.5572212837837838, 0.0], "isController": false}, {"data": ["2.1 queue join (waiter)", 10, 0, 0.0, 18.2, 9, 50, 10.5, 49.8, 50.0, 50.0, 2.555583950932788, 1.6471537183746487, 2.5458507698696655], "isController": false}, {"data": ["0.1 setup: guard target + JWT fixture self-test", 1, 0, 0.0, 3207.0, 3207, 3207, 3207.0, 3207.0, 3207.0, 3207.0, 0.3118178983473651, 0.0, 0.0], "isController": false}, {"data": ["3.0 queue status (buyer)", 5, 0, 0.0, 4.2, 4, 5, 4.0, 5.0, 5.0, 5.0, 1.7780938833570412, 0.7379784183854908, 1.904505245376956], "isController": false}, {"data": ["3.2 hold replay (same Idempotency-Key)", 5, 0, 0.0, 8.2, 7, 11, 8.0, 11.0, 11.0, 11.0, 1.820830298616169, 0.7553600691915513, 2.211668677166788], "isController": false}, {"data": ["3.6 sandbox webhook", 5, 0, 0.0, 14.8, 10, 19, 15.0, 19.0, 19.0, 19.0, 1.9223375624759709, 0.8072315936178392, 0.9138612552864283], "isController": false}, {"data": ["3.7 order (await ISSUED)", 5, 0, 0.0, 8.2, 6, 10, 8.0, 10.0, 10.0, 10.0, 2.004008016032064, 2.0783755010020037, 1.41063376753507], "isController": false}, {"data": ["3.8 checkout verdict: ISSUED", 5, 0, 0.0, 9.2, 0, 23, 1.0, 23.0, 23.0, 23.0, 2.012072434607646, 0.0019649144869215295, 0.0], "isController": false}, {"data": ["3.3 order (amount)", 5, 0, 0.0, 7.2, 6, 9, 6.0, 9.0, 9.0, 9.0, 1.8511662347278786, 1.605308219178082, 1.3030474824139207], "isController": false}, {"data": ["3.5 payment replay (same Idempotency-Key)", 5, 0, 0.0, 6.8, 6, 8, 7.0, 8.0, 8.0, 8.0, 1.9062142584826536, 1.3432853602744947, 1.9981742041555468], "isController": false}, {"data": ["2.2 queue status (poll)", 199, 0, 0.0, 4.165829145728643, 3, 11, 4.0, 5.0, 6.0, 9.0, 3.1453002260190615, 0.7599001880857924, 3.409765001422498], "isController": false}, {"data": ["4.1 AI ask", 50, 0, 0.0, 12.239999999999998, 9, 25, 11.0, 16.0, 21.24999999999998, 25.0, 2.5133205991756307, 1.2323615945762543, 2.004471354428471], "isController": false}, {"data": ["1.1 queue join (spike)", 20, 0, 0.0, 16.5, 9, 51, 11.0, 45.900000000000006, 50.75, 51.0, 4.842615012106537, 3.1212167070217918, 4.80667372881356], "isController": false}, {"data": ["0.3 setup: availability (ticket type)", 1, 0, 0.0, 7.0, 7, 7, 7.0, 7.0, 7.0, 7.0, 142.85714285714286, 76.45089285714286, 42.68973214285714], "isController": false}]}, function(index, item){
        switch(index){
            // Errors pct
            case 3:
                item = item.toFixed(2) + '%';
                break;
            // Mean
            case 4:
            // Mean
            case 7:
            // Median
            case 8:
            // Percentile 1
            case 9:
            // Percentile 2
            case 10:
            // Percentile 3
            case 11:
            // Throughput
            case 12:
            // Kbytes/s
            case 13:
            // Sent Kbytes/s
                item = item.toFixed(2);
                break;
        }
        return item;
    }, [[0, 0]], 0, summaryTableHeader);

    // Create error table
    createTable($("#errorsTable"), {"supportsControllersDiscrimination": false, "titles": ["Type of error", "Number of errors", "% in errors", "% in all samples"], "items": []}, function(index, item){
        switch(index){
            case 2:
            case 3:
                item = item.toFixed(2) + '%';
                break;
        }
        return item;
    }, [[1, 1]]);

        // Create top5 errors by sampler
    createTable($("#top5ErrorsBySamplerTable"), {"supportsControllersDiscrimination": false, "overall": {"data": ["Total", 393, 0, "", "", "", "", "", "", "", "", "", ""], "isController": false}, "titles": ["Sample", "#Samples", "#Errors", "Error", "#Errors", "Error", "#Errors", "Error", "#Errors", "Error", "#Errors", "Error", "#Errors"], "items": [{"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}]}, function(index, item){
        return item;
    }, [[0, 0]], 0);

});
